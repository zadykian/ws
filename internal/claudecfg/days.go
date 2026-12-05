package claudecfg

// KeepDays is how long claude keeps a session's transcript, as its cleanupPeriodDays, which mise's
// merge holds from the held keys' file. A prompt typed or pasted there may hold a token, and a side
// that cuts the prompts' recall cuts it so too.
const KeepDays = 90
