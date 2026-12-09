#!/bin/sh
# An example judge command for `cairn grade`: the exec protocol, with a
# placeholder where your model tool goes. Copy it, replace the one marked
# line, and name it in .cairn/cairn.toml:
#
#   [judge.exec]
#   command = ["./scripts/judge.sh"]
#   model   = "example-judge@2026-12"   # what this script answers as
#   env     = ["HOME"]                   # what your model tool needs
#   parallel = 1                         # calls at once, 1 to 8
#
# Cairn runs it once per criterion, without a shell, from the repository
# root; with parallel above 1 several copies run at once, so keep no state
# in a fixed file. One request (cairn.grade.request/1) arrives on stdin; one response
# (cairn.grade.response/1) goes to stdout. Exit non-zero on any failure: the
# first line of stderr is shown. It needs jq.
set -eu

request=$(cat)
criterion=$(printf '%s' "$request" | jq -r '.criterion.id')
content_hash=$(printf '%s' "$request" | jq -r '.doc.content_hash')

# If your model tool caches a prompt prefix, send .shared_prefix as that
# prefix and the rest of the prompt after it, jq '.prompt[(.shared_prefix|length):]'.
# Report "cached_prompt_tokens" in "usage" when the tool tells you.
# Replace this line: send the prompt to one pinned model and print its text.
answer=$(printf '%s' "$request" | jq -r '.prompt' | your-model-tool --model example-judge-2026-12)

jq -n --arg criterion "$criterion" --arg content_hash "$content_hash" --arg answer "$answer" '{
  schema: "cairn.grade.response/1",
  criterion: $criterion,
  content_hash: $content_hash,
  judge: {name: "example-judge", version: "2026-12"},
  answer: $answer
}'
