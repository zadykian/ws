-- Written by github.com/zadykian/ws, whose next run replaces any change made here.
-- ws's part of Rex's config: actions that start claude in a fork of this guest.
local ws = {}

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

return ws
