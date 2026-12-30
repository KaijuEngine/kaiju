#!/bin/sh
# Trace a Linux editor and its descendants without replacing Go's signal handlers.
# Use -D so the editor retains its real parent, PID and normal exit status.
set -eu
if [ "$#" -lt 1 ]; then
    echo "Usage: $0 ./kaijuengine.com [editor arguments...]" >&2
    exit 2
fi
log=$(mktemp "${TMPDIR:-/tmp}/kaiju-signals.XXXXXX")
printf 'Editor PID %s, parent %s, signal trace %s\n' "$$" "$PPID" "$log" >&2
exec strace -D -f -tt --seccomp-bpf -o "$log" \
    -e trace=kill,pidfd_send_signal -e signal=SIGTERM,SIGINT,SIGHUP,SIGKILL,SIGABRT,SIGSEGV \
    -- "$@"
