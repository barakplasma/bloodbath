---
title: Your app can teach agents how to use it
description: PocketOne apps can now hand a skill to every agent that connects over MCP. You write a SKILL.md, add one line to a hooks file, and nobody has to install anything.
date: 2026-12-27T00:21:51-08:00
author: Ben Allfree
tags: AI, MCP
image: /blog/img/your-app-can-teach-agents-how-to-use-it-social.png
---

I've been building a blog app on PocketOne, and I wanted an agent to be able to run it without ever opening the dashboard. The tools were the easy part, because every PocketOne app already has an MCP server at `/mcp`. But having a tool that publishes a post doesn't tell an agent how you like your posts written, or that it should show you the draft first.

That's what a skill is for. It's a Markdown file with instructions for a job, plus any other files it needs. Coding agents have had them for a while, and usually you install them on your own machine. I didn't want everyone who uses my app to have to install something, and MCP recently got an extension that lets a server hand out skills itself. So I added it to PocketOne, and it works in every app.

## Adding one

Say your app keeps track of bugs in a `bugs` collection, and you'd like agents to file good reports. Make a folder, `pb_hooks/bug-skill`, with a `SKILL.md` in it:

```markdown
---
name: report-a-bug
description: File a bug report in this app. Use when someone
  describes something that's broken or asks you to report a bug.
---

# Report a bug

Bugs are records in the `bugs` collection, with a `title`, `steps`,
`severity` and `status`.

1. Search the open bugs first with `pb_list_records`. If it's
   already there, show it to the person and stop.
2. Ask for the steps that make it happen, if you don't have them.
3. Pick a severity from [Severity](references/severity.md).
4. Show the person the report. When they're happy with it, save it
   with `pb_create_record` and the status `open`.

Write the title as what goes wrong and where: "Search finds nothing
after a rename", not "Search is broken".
```

It links to a second file, `references/severity.md`, which the agent only reads when it gets to that step:

```markdown
# Severity

- **high:** people lose data, or can't sign in.
- **normal:** a feature doesn't work.
- **low:** anything about how it looks.
```

Then add it from a hooks file:

```ts
// pb_hooks/skills.pb.ts
$mcp.addSkill({ path: `${__hooks}/bug-skill` })
```

There's no code for the bug reports themselves. The skill uses the record tools that are built into every app, and if you've made [your own tools](/docs/mcp/custom-tools), it can use those too.

## What the agent sees

An agent that connects gets the name and description of each skill, and reads the rest when a job calls for it. That's why the description says when to use it.

Skills over MCP are new, and not every client knows about them yet. Those clients get the same names and descriptions in the instructions they're sent when they connect, along with a tool called `mcp_read_skill` that reads the files. You don't have to do anything different for them.

When you edit the skill, the next agent to read it gets the new version. With skills that people install, you'd be waiting for everyone to update.

## Who gets it

By default it's everyone who can sign in, and the skill's name and description are listed in your app's public `/llms.txt`. If a skill is only for you, say so:

```ts
$mcp.addSkill({
  path: `${__hooks}/refunds-skill`,
  roles: ["_superusers"],
})
```

Anyone else who asks for that one is told there's no such skill.

A skill is only text, so it doesn't give an agent any new rights. If your API rules say someone can't close a bug, their agent can't either, whatever the skill says.

It ships in the next PocketOne alpha. [Give agents a skill](/docs/mcp/skills) walks through it, and the [MCP reference](/docs/extensions/mcp#skills) has every option.
