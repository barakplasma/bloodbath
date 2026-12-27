---
title: Give agents a skill
description: "Hand agents a skill for your app: write a SKILL.md, add it from a hooks file, and every agent that connects can read how to use your tools."
---

# Give agents a skill

Tools tell an agent what it can call. A skill tells it how to do a job with them: which steps, in which order, and what
your app expects. Your app hands the skill to agents when they connect, so nobody installs anything.

A skill is a folder with a `SKILL.md` and any files it refers to, in the
[Agent Skills](https://agentskills.io/specification) format.

This page adds a skill to the to-do app from [Build your own tools](custom-tools.md).

## 1. Write SKILL.md

Make the folder `pb_hooks/tasks-skill`, with this `SKILL.md`:

```markdown
---
name: weekly-tasks
description: Plan the week's tasks. Use when someone asks what to work on, or to plan or tidy up their tasks.
---

# Plan the week

1. Call `tasks_list_mine`. Every task has an id you need later.
2. Ask which tasks are finished, and call `tasks_complete_task` for each.
3. Add new ones with `tasks_add_task`. Write titles as described in [Task titles](references/titles.md).
```

- **`name`** is up to 64 lowercase letters, digits and single hyphens.
- **`description`** is what an agent reads to decide whether it needs the skill. Say what the skill does and when to use
  it, in up to 1024 characters.
- Agents read the whole of `SKILL.md`, so keep it short, and put details in other files.

The file it links to, `pb_hooks/tasks-skill/references/titles.md`:

```markdown
# Task titles

Start with a verb and name one thing to do: "Water the plants", not "Plants".
```

## 2. Add it

At the top level of a hooks file:

```ts
// pb_hooks/tasks.pb.ts
$mcp.addSkill({ path: `${__hooks}/tasks-skill` })
```

A short skill can be in the hooks file itself:

```ts
$mcp.addSkill({
  name: "weekly-tasks",
  description: "Plan the week's tasks. Use when someone asks what to work on.",
  body: "# Plan the week\n\nCall tasks_list_mine first. Ask which tasks are finished before you complete any.",
})
```

If the skill can't be read or isn't valid, `addSkill` throws and says what's wrong.

## 3. Choose who gets it

Everyone who can sign in gets a skill, and its name and description are public in your app's
[`/llms.txt`](/docs/llms-txt). To give it to some accounts only, list their auth collections in `roles`:

```ts
$mcp.addSkill({ path: `${__hooks}/refunds-skill`, roles: ["_superusers"] })
```

Superusers get it only when `_superusers` is in the list. For anyone else the skill doesn't exist: it isn't listed, and asking for it by name gets the same answer as a skill
that was never there.

A skill is text. It gives an agent no rights: the calls it describes are checked like any others. An agent
[limited to scopes](index.md#whats-covered) still gets every skill its account gets.

## How agents read it

- **Clients that support skills over MCP** list your skills and load the one that fits, by MCP's
  [Skills extension](https://modelcontextprotocol.io/extensions/skills/overview).
- **Other clients** are told each skill's name and description when they connect, and read one with the
  `mcp_read_skill` tool.
- **Clients that show resources** also list the skill's files there, under `skill://weekly-tasks/`.

## Try it

Connect an MCP client ([Connect an MCP client](index.md#connect-an-mcp-client)) and ask for something the skill covers. Or
read it yourself, with a user's token as in [Build your own tools](custom-tools.md#try-it):

```bash
curl -s -X POST http://127.0.0.1:8090/mcp -H "Authorization: Bearer $TOKEN" -H 'content-type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mcp_read_skill","arguments":{"skill":"weekly-tasks"}}}'
```

Edit the skill and the next read gets the new text. A connected client may keep the old list for up to a minute.

## What's in the folder

Every file in the folder can be read by whoever gets the skill, so put only the skill's files there. Hidden files (names
that start with a dot) and symbolic links are left out. A skill holds at most 512 files and 16 MB, a file 4 MB, and
`SKILL.md` 256 KB.

## Next

- Every option: [MCP reference](/docs/extensions/mcp#skills).
- Skills that teach a coding agent to write your app's code: [LLM skills for coding agents](/docs/agents).
