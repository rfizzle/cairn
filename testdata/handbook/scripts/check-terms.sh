#!/bin/sh
# The handbook's term check in its --cairn mode: read the exec request on
# stdin and answer in the exec response format. The fixture bans no term, so
# the answer is always that nothing was found.
cat >/dev/null
printf '%s\n' '{"schema":"cairn.exec.response/1","findings":[]}'
