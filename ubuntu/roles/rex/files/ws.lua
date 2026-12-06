-- Written by github.com/zadykian/ws, whose next run replaces any change made here.
-- ws's part of Rex's config: actions that start claude in a fork of this guest, and enter it again.
local ws = {}

-- rexbin is the package's rex, which an action runs to read panes beyond its own session.
local rexbin = "/usr/bin/rex"

-- label is a session's name, new at each second: s and the date as YYMMDDhhmmss.
function ws.label()
    -- UTC, as the end of summer time repeats an hour of local time, and with it a label.
    return os.date("!s%y%m%d%H%M%S")
end

-- line is what a new session's shell runs: claude in the fork named label, then the fork's removal,
-- which the guard refuses where the fork holds work. Once the fork is gone the pane drops its label.
function ws.line(label)
    return "fork --name "
        .. label
        .. " -- ws ubuntu guest claude session; ws ubuntu guest fork remove "
        .. label
        .. " && rex block rename shell"
end

-- dir is the directory of the shell that runs the action, else root's home: an action that no pane
-- runs, as by rex do with no -b, has none.
function ws.dir()
    local ok, process = pcall(rex.block.call, "com.superlogical.terminal", "process")
    local cwd = ok and type(process) == "table" and process.foreground and process.foreground.cwd
    if type(cwd) == "string" and cwd:sub(1, 1) == "/" then
        return cwd
    end
    return "/root"
end

-- rexrun runs rex with args and returns what it printed. It raises where rex fails.
function ws.rexrun(args)
    local argv = { rexbin }
    for _, arg in ipairs(args) do
        argv[#argv + 1] = arg
    end
    local result, err = rex.exec(argv, { timeout = 5 })
    if result == nil then
        error(table.concat(argv, " ") .. ": " .. tostring(err))
    elseif not result.ok then
        error(table.concat(argv, " ") .. ": " .. result.stderr)
    end
    return result.stdout
end

-- rexjson is rexrun's output decoded, for a command that prints JSON.
function ws.rexjson(args)
    local value, err = rex.json.decode(ws.rexrun(args))
    if value == nil then
        error("rex " .. table.concat(args, " ") .. ": " .. tostring(err))
    end
    return value
end

-- forked_panes lists the panes that a fork's session made, as {id, label}, label the fork's name.
-- It walks the sessions, as rex block ls takes one session for JSON, and passes over a session that
-- ends during the walk.
function ws.forked_panes()
    local panes = {}
    for _, session in ipairs(ws.rexjson({ "ls", "--json" }).sessions or {}) do
        local ok, listed = pcall(ws.rexjson, { "block", "ls", "-s", session.session_id, "--json" })
        for _, block in ipairs(ok and listed.blocks or {}) do
            local label = type(block.label) == "string"
                and block.label:match("^fork:([a-z0-9%-]+)$")
            if label then
                panes[#panes + 1] = { id = block.block_id, label = label }
            end
        end
    end
    return panes
end

-- at_prompt reports whether the pane shows its shell: bash, root's shell, is its first process and
-- the one in front. A shell that ran exec keeps its pid, but takes the program's name.
function ws.at_prompt(id)
    local process = ws.rexjson({ "block", "call", "-b", id, "process" })
    return process.child ~= nil
        and process.foreground ~= nil
        and process.child.pid ~= nil
        and process.foreground.pid == process.child.pid
        and process.foreground.name == "bash"
end

rex.action({
    name = "ws_forked_claude",
    title = "New forked Claude session",
    run = function()
        local label = ws.label()
        local session, err = rex.call("session.create", {
            label = label,
            initial_windows = {
                {
                    window_label = label,
                    layout = rex.layout.block({
                        flavor = "com.superlogical.terminal.shell",
                        label = "fork:" .. label,
                        options = { cwd = ws.dir(), initial_input = ws.line(label) .. "\n" },
                    }),
                },
            },
        })
        if session == nil then
            error(err or "session.create made no session")
        end
        return label
    end,
})
rex.bind("ctrl+cmd+n", "ws_forked_claude")

-- The line of each forked pane that shows a shell is typed again, so one key follows a reboot.
-- A label is left where any of its panes runs a program or fails its read, as its fork may be
-- live. The first pane of each other label takes the line.
rex.action({
    name = "ws_reenter_forks",
    title = "Re-enter the forked sessions",
    run = function()
        local labels, first, busy, entered = {}, {}, {}, {}
        for _, pane in ipairs(ws.forked_panes()) do
            local ok, idle = pcall(ws.at_prompt, pane.id)
            if not (ok and idle) then
                busy[pane.label] = true
            elseif first[pane.label] == nil then
                first[pane.label] = pane.id
                labels[#labels + 1] = pane.label
            end
        end
        for _, label in ipairs(labels) do
            -- A pane closed since its read fails alone: the labels after it still get the line.
            local send = { "block", "send", "-b", first[label], ws.line(label) .. "\n" }
            if not busy[label] and pcall(ws.rexrun, send) then
                entered[#entered + 1] = label
            end
        end
        return table.concat(entered, " ")
    end,
})
rex.bind("ctrl+cmd+r", "ws_reenter_forks")

return ws
