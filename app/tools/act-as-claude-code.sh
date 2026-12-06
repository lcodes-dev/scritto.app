#!/bin/sh
# Plays Claude Code for the screenshots (Linux): once the MCP server allows
# drafts, it adds a to-do, writes a note and drafts a reply about "Dinner on Friday".
#   tools/act-as-claude-code.sh &   then take the screenshots
set -e
started=$(date +%s)
key_file="${XDG_CONFIG_HOME:-$HOME/.config}/scritto/mcp.json"
until [ -f "$key_file" ] && [ "$(stat -c %Y "$key_file")" -ge "$started" ]; do sleep 1; done
key=$(sed 's/.*"key":"\([^"]*\)".*/\1/' "$key_file")
port=$(sed 's/.*"port":\([0-9]*\).*/\1/' "$key_file")
call() {
  curl -s "http://127.0.0.1:$port/mcp" -H "Authorization: Bearer $key" -H "Mcp-Session-Id: claude-code.screenshots" \
    -H "Content-Type: application/json" --data-binary "$1"
}
tool() {
  call "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"$1\",\"arguments\":$2}}"
}
call '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"claude-code"}}}' >/dev/null
until tool search_mail '{"query":"dinner on friday"}' | grep -q '"isError":false'; do sleep 1; done
conversation_id=$(tool search_mail '{"query":"dinner on friday"}' | sed 's/.*conversation_id \([^ ]*\) .*/\1/')
until tool list_todos '{}' | grep -q '"isError":false'; do sleep 1; done
tool add_todo "{\"title\":\"Book the table for four\",\"conversation_id\":\"$conversation_id\"}" >/dev/null
tool write_note "{\"title\":\"Dinner on Friday\",\"text\":\"Table for four at eight.\\nTODO: Ask Giulia about the wine\",\"conversation_id\":\"$conversation_id\"}" >/dev/null
tool write_reply "{\"conversation_id\":\"$conversation_id\",\"text\":\"Count me in! See you at eight, I'll bring the wine.\"}" >/dev/null
