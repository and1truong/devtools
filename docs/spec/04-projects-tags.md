# Spec transcription: 04-projects-tags.md (capture page 07)

> Faithful transcription of a screen capture. Wording kept as written; spelled-out
> punctuation kept verbatim. Line numbers are the editor line numbers in the capture.
>
> The capture has no file-name header; it is identified as 04-projects-tags by content.
>
> LINES 1-30 ARE MISSING. Per the README (line 11), that part covers projects:
> assignment, inference from cwd, aliases, rename, merge, and delete (section 1), and
> the start of section 2 (tags). Gaps are filled by decisions in `docs/plan/`, not here.

31. Subsection 2.1 covers normalization. The normalization runs in this order. First, lowercase the tag, turn each run of whitespace into one dash, and trim both ends. Second, drop empty tags, and drop duplicates, keeping the first. Third, a tag longer than 40 characters produces an error reading tag, followed by the tag name in double quotes, followed by "longer than 40 chars". Fourth, more than 30 distinct tags produces the error "at most 30 tags". Fifth, sort alphabetically. There is no allowed-character list beyond whitespace handling. For example, the list of "Bug Fix", "bug-fix", " wip ", and an empty string becomes bug-fix and wip.

33. Subsection 2.2 covers assignment. The PUT endpoint at api slash session slash tags takes a body with the fields id and tags. If id is malformed, the response is status 400 with the message "bad id". It does not check whether the session exists. It replaces all of the session's tags with the new list. A tag that is no longer used by any session is removed from the shared catalog. The interface has no button to delete a tag. Success returns status 200 with a body containing tags, normalized, and an empty array if there are none. A normalization error returns status 400. Bad JSON returns status 400 with the message "bad json".

35. Subsection 2.3 covers the list, at the GET endpoint at api slash tags. It returns an array of objects, each with the fields name and count, including only tags used by at least one session. The array is sorted by usage count, descending, and then by name, ascending.

37. Subsection 2.4 covers rename and merge, at the PATCH endpoint at api slash tags, which takes a body with the fields name and newName. Both names are normalized. If the old name is empty after normalization, or does not exist, the response is status 404 with the message "tag not found". If the new name is empty after normalization, the response is status 400 with the message "tag name is empty". If the new name is too long, the response is status 400. If the new name already exists, the two tags are merged: sessions with the old tag gain the new tag, and the old tag is deleted. If the new name does not exist, the tag is renamed in place. If the two names are the same after normalization, nothing is done, and the response still returns that name. Success returns status 200 with a body containing name, which is the normalized new name. The global effect is that every session with the old tag is affected.

39. Subsection 2.5 covers tags when applying a suggestion. Applying a suggestion, described in module 03, section 8.4, merges the suggested tags with existing tags, and then normalizes them. The limit of 30 applies.

41. Section three covers filtering and editing in the UI. The left bar of the session list filters by project, one project at a time, and by tag, one tag at a time. Renaming uses the pencil icon, described in module 02, section 8.4. In session detail, choose the project through the menu, described in module 02b, section 3.2. Add or remove tags through chips and the input labeled "+ tag", described in module 02b, section 3.1. The "+ tag" input has a maximum of 40 characters, offers suggestions from the existing tag list, and treats commas as separators between multiple tags.

43. Section four covers the impact on other modules. Insights: the project list, with a maximum of 40, and the tag list, with a maximum of 60 chosen by usage count, are included in the summary prompt, described in module 03, section 4. Changes to projects and tags affect future suggestions, not existing insights. Tracker: the tracker item's project is a separate list, but it is merged with session projects when choosing, as module 07 describes. Budget: not related. Prompt library: library tags are a separate catalog, not shared with session tags, as module 06 describes.

45. Section five covers notes. Renaming a project changes only the display name and the alias; it does not change the id or the manual assignments of sessions. Merging projects and renaming projects are two different ways to handle name collisions. Merging moves sessions, while renaming keeps sessions following the new name through the alias.

[END OF FILE at line 46.]
