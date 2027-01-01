#!/usr/bin/env bash

cat >/dev/null || true

if command -v notify-send >/dev/null 2>&1; then
	notify-send -a agy -t 5000 'agy' 'Ready for next command' \
		>/dev/null 2>&1 &
fi

if [[ -w /dev/tty ]]; then
	printf '\033]777;notify;agy;Ready for next command\007' \
		>/dev/tty 2>/dev/null || true
fi

printf '{}\n'
