#!/bin/sh
set -eu
command -v age >/dev/null
test -s /etc/quran-habit-backup.recipient
install -d -m 700 /var/backups/quran-habit
install -m 644 scripts/systemd/quran-habit-backup.service /etc/systemd/system/
install -m 644 scripts/systemd/quran-habit-backup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now quran-habit-backup.timer
