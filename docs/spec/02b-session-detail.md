# Spec transcription: 02b-session-detail.md (capture page 05)

> Faithful transcription of a screen capture. Wording kept as written; spelled-out
> punctuation kept verbatim. Line numbers are the editor line numbers in the capture.
>
> The capture has no file-name header; it is identified as 02b-session-detail by
> 01-platform line 39 ("zero two b dash session detail dot md, section 9") and by its
> content (section nine = the right panel, section ten = single-message page).
>
> LINES 1-54 ARE MISSING, and the start of line 55 is cut off (the capture begins in
> the middle of line 55). Missing content presumably covers the session detail screen
> (sections 1-8 and the start of section 9 / subsection 9.1). Gaps are filled by
> decisions in `docs/plan/`, not here.

55. [beginning of line MISSING] … has a tooltip with the section name followed by its number in square brackets, and a status dot that shows running, warning, or ok. The icon slightly enlarges on hover. The panel header holds the title, which defaults to "Session", then the buttons "Expand all" and "Collapse all", and a close button with the tooltip "Close panel (Esc)". The panel footer holds a double-right chevron button with the tooltip "Collapse panel", or a double-left chevron with the tooltip "Open panel". Clicking an icon opens that section, collapses the others, and scrolls to the section. Clicking the icon again, when it is the only open section, closes the panel. Clicking a section title toggles only that section. A collapsed section shows one preview line and a status dot. Section content is built only on first open. The whole panel is hidden on narrow screens under 900 px. The keys one through nine open section N, and Esc closes the panel. By default, Overview is open. If the session has a "learnings" insight, Insights opens instead.

57. Subsection nine point two covers Insights. It is shown when a session record exists. It has one block per insight kind other than the summary. The default kind is "learnings", and the server may add other kinds. Each block header has the kind name, a button labeled "Generate", "Regenerate", or "Running…" depending on the state, and a cross button with the tooltip "Delete". While running, the block shows a "Running…" line and a Cancel button. With content, the block shows "outdated" if stale, then the date and the model, then Markdown. The block footer reads "Generate sends this conversation (text, clipped tool output) to the model through Claude Code." See module eleven about that note. When collapsed, the preview reads "running…", or "learnings" followed by a check mark, or "none yet".

59. Subsection nine point three covers Overview. Its metrics are the number of messages; the total cost, which is the higher of the two figures defined in module zero two, section three point three, and is the same figure the session list shows; the number of tool calls, followed, when there are any, by "· N errors" and "· N failed requests"; and the active time. Active time adds up the gaps between consecutive entries when a gap is under 5 minutes. Its label reads "active", then the real time, then "wall". Without timestamps, it shows an em dash and "no timestamps". The session info lists the cwd, start time, last entry, number of thinking blocks, stop reasons, file size in KB, and id.

61. Subsection nine point four covers Tools. Each tool name gets a horizontal bar, and each bar's length is proportional to the most-used tool. Thinking level changes show as "level times N".

63. Subsection nine point five covers Models and tokens. Each model gets a pill labeled with its name, then "times" and the number of switches. A stacked token bar comes with a legend: input in blue, output in green, cache read in purple, and cache write in yellow. The total is shown in compact form.

65. Subsection nine point six covers In this session. It has one line per user message, showing the time and the first 140 characters. Clicking a line opens that message. If there are no user messages, it shows "No user messages."

67. Subsection nine point seven covers Events. It shows a count for each other event type, including compaction. A warning dot appears if there are failed requests. If there are no other events, it shows "No other events."

69. Section ten covers the single-message page. Its path is slash s slash, the encoded file, slash m slash, and the message id. If the message is not found, the breadcrumb reads Sessions, then the session name, and the content reads "Message", then the id, then "not found in this session."

71. The top bar has a breadcrumb that reads Sessions, then the session name, then "message N of M". Next is a Previous button with an up arrow and the tooltip "Previous message (k)", and a Next button with a down arrow and the tooltip "Next message (j)". Both are disabled at the start and end. Then comes Save as prompt, for user messages only, and then Copy link.

73. The navigation list holds every message except tool results, including system messages.

75. The header holds a role chip and a title. For a user message, the title is "User message at" followed by the time. For a reply, it is "Reply at" followed by the time. For a system prompt, it is "System prompt at" followed by the time. For other roles, it is the role, then the word "at", then the time.

77. The info line shows the model, the thinking level, the text "N in · N out · N cached", the cost, the stop reason, and "msg" followed by the id.

79. A system message gets a details block labeled "system prompt", which contains the original content, or the parts as JSON. Other messages show Markdown, thinking as a collapsed block, and "[image]" if there is an image. They also show a "Tool calls · N" section, where each call has a name, a hint, and a label reading "error", "ok", or "no result". Bash calls use the terminal block. Other tools get a collapsed "arguments" block, then "result" or "error result". If there is a sub-agent, the sub-agent block is added.

81. The neighbor cards are labeled previous, with a left arrow, and next, with a right arrow. Each card shows the role, the time, and the first 160 characters, or "(tool calls only)".

83. The right panel has two sections, both open by default. The Message section shows key-value info: role, position written as "N / M", parent, id, tokens, and cost. The In this session section lists the user turns, each with a hash sign and its number. The current one has a left-pointing triangle and the word "current" beside it.

85. The keys j and k navigate between messages.

[END OF FILE at line 86.]

Transcriber notes: "[image]" is shown in italics in the capture. "Save as prompt" belongs to the Prompt library module, which is out of scope for the rebuild (see plan).
