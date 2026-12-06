#!/usr/bin/env python3
"""Dump the live Compose database, encrypt it, and upload it to the alert chat."""

import argparse
import datetime
import fcntl
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import urllib.request
import uuid


def container_env(name):
    data = json.loads(subprocess.check_output(["docker", "inspect", name]))[0]
    return dict(item.split("=", 1) for item in data["Config"]["Env"] if "=" in item)


def create_backup(directory, recipient):
    stamp = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    destination = directory / ("quran-habit-" + stamp + ".dump.age")
    with tempfile.NamedTemporaryFile(dir=directory, suffix=".tmp", delete=False) as temporary:
        temporary_path = Path(temporary.name)
    try:
        # Credentials remain in the live DB container; no .env is evaluated.
        with tempfile.TemporaryFile() as errors:
            dump = subprocess.Popen([
                "docker", "exec", "quran-habit-postgres", "sh", "-c",
                'exec pg_dump -Fc --no-owner --no-acl -U "$POSTGRES_USER" "$POSTGRES_DB"',
            ], stdout=subprocess.PIPE, stderr=errors)
            try:
                with dump.stdout:
                    encrypted = subprocess.run([
                        "age", "-r", recipient, "-o", str(temporary_path),
                    ], stdin=dump.stdout, capture_output=True, timeout=180)
                dump_status = dump.wait(timeout=30)
            finally:
                if dump.poll() is None:
                    dump.kill()
                    dump.wait()
            if encrypted.returncode or dump_status:
                raise RuntimeError("Database dump or encryption failed")
        os.chmod(temporary_path, 0o600)
        temporary_path.replace(destination)
        return destination
    finally:
        temporary_path.unlink(missing_ok=True)


def upload_backup(path):
    bot_env = container_env("quran-habit-bot")
    grafana_env = container_env("quran-habit-grafana")
    chat_id = grafana_env.get("ALERT_CHAT_ID") or bot_env.get("ADMIN_USER_ID")
    if not chat_id:
        raise RuntimeError("No Telegram backup destination configured")
    data = path.read_bytes()
    if len(data) > 49 * 1024 * 1024:
        raise RuntimeError("Encrypted backup exceeds Telegram upload limit")
    checksum = hashlib.sha256(data).hexdigest()
    boundary = "quran-backup-" + uuid.uuid4().hex
    caption = "Quran Habit: encrypted PostgreSQL backup\n" + path.name + "\nSHA256: " + checksum
    fields = {"chat_id": chat_id, "caption": caption}
    body = bytearray()
    for name, value in fields.items():
        body.extend(("--" + boundary + '\r\nContent-Disposition: form-data; name="' + name + '"\r\n\r\n' + value + "\r\n").encode())
    body.extend(("--" + boundary + '\r\nContent-Disposition: form-data; name="document"; filename="' + path.name + '"\r\nContent-Type: application/octet-stream\r\n\r\n').encode())
    body.extend(data)
    body.extend(("\r\n--" + boundary + "--\r\n").encode())
    request = urllib.request.Request(
        "https://api.telegram.org/bot" + bot_env["BOT_TOKEN"] + "/sendDocument",
        data=bytes(body), headers={"Content-Type": "multipart/form-data; boundary=" + boundary},
    )
    proxy = bot_env.get("HTTPS_PROXY")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({"https": proxy} if proxy else {}))
    try:
        with opener.open(request, timeout=120) as response:
            result = json.load(response)
        if not result.get("ok"):
            raise RuntimeError("Telegram rejected encrypted backup")
    except Exception:
        # urllib errors can contain the token-bearing URL. Keep logs secret-free.
        raise RuntimeError("Telegram encrypted-backup upload failed; local backup retained") from None
    return result["result"]["message_id"], checksum


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", type=Path, default=Path("/var/backups/quran-habit"))
    parser.add_argument("--recipient-file", type=Path, default=Path("/etc/quran-habit-backup.recipient"))
    args = parser.parse_args()
    os.umask(0o077)
    args.directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    recipient = args.recipient_file.read_text().strip()
    if not recipient.startswith("age1") or len(recipient.split()) != 1:
        raise RuntimeError("Invalid age backup recipient")
    with (args.directory / ".backup.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        path = create_backup(args.directory, recipient)
        message_id, checksum = upload_backup(path)
        print(json.dumps({"backup": str(path), "bytes": path.stat().st_size, "sha256": checksum, "telegram_message_id": message_id}))


if __name__ == "__main__":
    main()
