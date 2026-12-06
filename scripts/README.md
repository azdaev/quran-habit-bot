# Scripts

**`log-parser.html`** — open it in a browser and paste a broadcast log.

**Backups.** `backup_prod.py` dumps the database, encrypts it with
[age](https://age-encryption.org) and sends it to `ALERT_CHAT_ID` in Telegram.
A copy also stays in `/var/backups/quran-habit`.

Set it up:

```sh
age-keygen -o identity.agekey     # on your own machine; this key never goes to the server
age-keygen -y identity.agekey     # prints the public key
```

On the server, put that public key in `/etc/quran-habit-backup.recipient` and
run `sh scripts/install_backup.sh`. It backs up daily at 03:30 UTC.

Restore into an empty database:

```sh
age --decrypt -i identity.agekey backup.dump.age \
  | pg_restore --exit-on-error --no-owner --no-acl --dbname=quran_restore
```

Lose the key and the backups are gone, so keep a second copy.
