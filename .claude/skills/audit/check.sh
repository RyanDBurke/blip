#!/usr/bin/env bash
# Checks that docs/audit.md and the AUDIT_#### code comments agree.
# Prints each mismatch and exits 1 if there are any. See SKILL.md.
#
# One awk process does all the work: starting a process per comment is slow
# on Windows.
set -u
cd "$(git rev-parse --show-toplevel)" || exit 2
doc=docs/audit.md
[ -f "$doc" ] || { echo "no $doc"; exit 2; }

# Comments in tracked files, as file:line:text.
git grep -nE '(//|#|<!--) AUDIT_[0-9]{4}:' -- . ":!$doc" ':!.claude/skills' |
awk -v doc="$doc" '
function problem(s) { print "MISMATCH: " s; bad = 1 }

# above finds the comment for id over line n of file: the nearest one with only
# comments and blank lines between. Returns its line number, or 0.
function above(file, n, id,    text, i, at) {
  at = 0
  for (i = 1; i < n; i++) {
    if ((getline text < file) <= 0) break
    if (index(text, id ":")) at = i
    else if (text !~ /^[ \t\r]*(\/\/|#|<!--|$)/) at = 0
  }
  close(file)
  return at
}

BEGIN {
  while ((getline line < doc) > 0) {
    if (line ~ /^\| *AUDIT_[0-9]+ *\|/) {
      split(line, col, / *\| */)
      inTable[col[2]] = col[6]
    } else if (line ~ /^### AUDIT_[0-9]+:/) {
      id = substr(line, 5, 10)
      ids[++n] = id
      if (id != sprintf("AUDIT_%04d", n)) problem("expected " sprintf("AUDIT_%04d", n) ", found " id)
    } else if (line ~ /^- \*\*Status:\*\*/) {
      status[id] = substr(line, 15)
    } else if (line ~ /^- \*\*Location\(s\):\*\*/ && status[id] == "Open") {
      while (match(line, /`[^`]+:[0-9]+`/)) {
        locID[++locs] = id
        loc[locs] = substr(line, RSTART + 1, RLENGTH - 2)
        line = substr(line, RSTART + RLENGTH)
      }
    }
  }
  for (i = 1; i <= n; i++) {
    id = ids[i]
    if (status[id] == "Open") open++
    if (!(id in inTable)) problem(id " is missing from the summary table")
    else if (inTable[id] != status[id]) problem(id " is \"" inTable[id] "\" in the table but \"" status[id] "\" in its section")
  }
  for (id in inTable) if (!(id in status)) problem(id " is in the table but has no section")
}

# Each comment.
{
  match($0, /^[^:]+:[0-9]+/)
  where = substr($0, 1, RLENGTH)
  match($0, /AUDIT_[0-9]+:/)
  id = substr($0, RSTART, RLENGTH - 1)
  comments++
  commented[id] = 1
  if (status[id] != "Open") problem("the comment at " where " is for " id ", which is not Open")
  else at[where " " id] = 1
}

END {
  for (i = 1; i <= n; i++)
    if (status[ids[i]] == "Open" && !(ids[i] in commented)) problem(ids[i] " is Open but has no code comment")
  for (i = 1; i <= locs; i++) {
    match(loc[i], /:[0-9]+$/)
    file = substr(loc[i], 1, RSTART - 1)
    line = above(file, substr(loc[i], RSTART + 1) + 0, locID[i])
    if (line) delete at[file ":" line " " locID[i]]
    else problem(locID[i] ": no comment above " loc[i])
  }
  for (w in at) problem("the comment at " w " is not in that entry'"'"'s Location(s)")
  if (!bad) print "OK: " open + 0 " open entries, " comments + 0 " comments, all matched"
  exit bad
}'
