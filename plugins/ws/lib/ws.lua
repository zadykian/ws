-- The plugin calls `ws unit` once per hook, with the names the hook is given: units, which is every
-- unit of the side. ws finds its side's specs itself, and holds every check: this file passes names
-- and states alone.
local cmd = require("cmd")

local M = {}

local function quote(s)
    return "'" .. s:gsub("'", "'\\''") .. "'"
end

local BINARY = "/usr/local/bin/ws"

-- binary is the machine's one ws, or nil where none is at its path. mise installs none.
function M.binary()
    local out = cmd.exec("[ -x " .. BINARY .. " ] && echo " .. BINARY .. " || true")
    return out:match("(%S+)")
end

local function command(bin, verb, pkgs, flags)
    local line = { quote(bin), "unit", verb, flags or "" }
    for _, pkg in ipairs(pkgs) do
        table.insert(line, quote(pkg.name))
    end
    return table.concat(line, " ")
end

-- read returns each state by name, from a line per name: NAME, a tab, the state.
function M.read(bin, pkgs)
    local states = {}
    for name, state in cmd.exec(command(bin, "read", pkgs)):gmatch("([^\t\n]+)\t([^\n]*)") do
        states[name] = state
    end
    return states
end

-- write runs ws on mise's own stdin and output, a dry run's diffs among it, and fails where ws
-- fails. A unit may ask a person, as gh's login on the Mac does, and mise's os.execute gives its
-- child /dev/null.
function M.write(pkgs, dry_run)
    local bin = M.binary()
    if not bin then
        error(BINARY .. " is missing: install.sh writes it")
    end
    local code = cmd.stream(command(bin, "write", pkgs, dry_run and "--dry-run" or ""))
    if code ~= 0 then
        error("ws unit write exited " .. tostring(code))
    end
end

return M
