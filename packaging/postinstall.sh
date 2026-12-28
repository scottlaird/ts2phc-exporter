#!/bin/sh
set -e
if [ -e /etc/systemd/system/ts2phc-exporter.service ]; then
    echo "ts2phc-exporter: /etc/systemd/system/ts2phc-exporter.service overrides this package's service."
    echo "ts2phc-exporter: move its options to /etc/default/ts2phc-exporter, then delete it."
fi
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    systemctl enable ts2phc-exporter.service >/dev/null 2>&1 || true
    systemctl restart ts2phc-exporter.service || true
fi
