# Spec transcription: 03-insights.md (capture page 06)

> Faithful transcription of a screen capture. Wording kept as written; spelled-out
> punctuation kept verbatim. Line numbers are the editor line numbers in the capture.
>
> The capture has no file-name header; it is identified as 03-insights by content
> (insight storage, GET/POST/DELETE api slash insights, suggestions).
>
> LINES 1-22 ARE MISSING. Per the README and 01-platform section 3, that part
> presumably covers summaries, learnings, the default prompt texts ("The default content
> is in module 03"), the instruction table / kinds, the transcript content contract sent
> to the AI (text and clipped tool output only), and the first part of suggestion
> handling (line 23 starts with "The second part is cleaning the suggestion"). Gaps are
> filled by decisions in `docs/plan/`, not here.

23. The second part is cleaning the suggestion. The title is kept if it is one line and at most 100 characters. Otherwise it is dropped. The project is kept if it is valid under the project rules in module four. Otherwise it is dropped. The tags are normalized under the tag rules in module four. If normalization fails, all tags are dropped. After that, at most 6 tags are kept. The reason is whitespace-collapsed and cut at 160 characters. If the title, the project, and the tags are all empty, the suggestion is not saved.

25. The TL;DR rule applies to all kinds. If the first line of the content, after trimming whitespace, starts with "TL;DR:", the rest of that line becomes the tldr shown in the list. Otherwise, the tldr is empty.

27. Section 7 covers storing insights. Each pair of session and kind is a single record. Saving a new one overwrites the old one. The stored data includes the content, the model, the session file's size and modification time at creation time, the creation time, the suggestion if there is one, and the suggestion state. The file size and modification time are used to decide whether the insight is stale or fresh. The suggestion state is one of three values: pending, which is the default when a new suggestion exists, applied, or dismissed. Regenerating resets the suggestion state to pending.

29. Section 8 covers the endpoints. Section 8.1 covers the read endpoint, GET api slash insights, with the query parameter file. On 200, the response is an object with an insights array and a kinds array. The kinds array is "learnings" and "summary". Each insight has the fields kind, content, model, srcSize, srcMod, createdAt, suggest, and suggestState. The model field is omitted if empty. The srcMod field is in milliseconds. The createdAt field is in seconds. The suggest field is omitted if there is no suggestion. The suggestState field is omitted while the suggestion is pending. The suggest object has the optional fields title, project, tags, reason, and projectKnown. The projectKnown field is computed at response time and is not stored. It is true if a registered project exists, or if one is derived with the same name, compared without regard to case. The errors are 400 with "bad file" or "not a session file", and 404 with "not found".

31. Section 8.2 covers the create endpoint, POST api slash insights, with the body fields file and kind. The check order runs as follows. First, bad JSON gives 400 with "bad json". Second, a kind that is not in the effective instruction table gives 400 with "unknown kind". Third, a problem with the file gives 400 or 404. Fourth, if a request for the same session and kind is already in progress, the response is 409 with "already generating". The lock is held for the whole request and released when the request finishes. Requests with a different kind or a different session may run in parallel. Fifth, if the transcript cannot be built, the response is 500. Sixth, the AI is called synchronously, for up to 5 minutes. An error gives 502 with the message. Finally, the insight is saved and returned. Success returns 200 with the saved insight. The current behaviour is that closing or cancelling the request in the browser also cancels the server-side call, because that call uses the request's context. In that case, nothing is stored. Whether this should change is an open question in the file named eleven open questions dot md.

33. Section 8.3 covers the delete endpoint, DELETE api slash insights, with the query parameters file and kind. Success returns 200 with an object whose ok field is the string "1". Deleting a kind that does not exist still returns 200. The errors are 400, 404, and 500.

35. Section 8.4 covers applying a suggestion, served by POST api slash insights slash suggestion. The body has file and action, and it may also have title, project, and tags. The action is either apply or dismiss. The check order is JSON first, then file, then action.

37. For dismiss, the state is set to dismissed. If there is no suggestion, the response is 404 with "no suggestion to update".

39. For apply, each part is applied in order, and each part is applied only when it has a non-empty value. First, the title is validated. It must be one line and at most 200 characters, and an invalid title gives 400. A valid title is then set as the session title. Second, the project is assigned. The project is found or created, and an invalid project gives 400. Third, the tags are merged with the session's existing tags. The result is checked against the limit of 30 tags, and exceeding that limit gives 400. Finally, the state is set to applied. If there is no saved suggestion, the response is 404 at the fourth step. However, the first three steps have already been applied by then. The operation is not atomic, as module eleven explains. Any other action gives 400 with "unknown action". Success returns 200 with an object whose state is "applied" or "dismissed".

41. Nothing is applied automatically. The pending state only changes when the user clicks.

43. Section 9 covers UI display. In the session list, an "outdated" dot appears when the summary is stale. A "◇ suggestions" dot appears when a suggestion is pending. The session summary block and the side panel are described in the file named zero two b session detail dot md, in sections 4 and 9.2. For an existing insight, the button reads "Regenerate". While an insight is being generated, the button reads "Running…". When there is no insight yet, the button reads "Generate".

45. Section 10 covers summary staleness rules. An insight is stale when the session file's size or modification time differs from its values at creation. A stale insight is not regenerated automatically. Changing the instruction configuration does not make an insight stale. Only a change to the session file does.

[END OF FILE at line 46.]

Transcriber notes: line 23 reads "at most 100 characters" for the suggested title while line 39 reads "at most 200 characters" for applying a title; both are transcribed as seen. Line 39 says "the session title"; whether that is the user-set name or a separate title field is not stated in the captured text.
