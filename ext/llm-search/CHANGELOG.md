# LLM Search changelog

Changes to `ext/llm-search`, newest first. A user-visible change adds its line under `## Unreleased` in the same
commit. Each PocketOne release raises this extension's `version:` when there's something under `## Unreleased` and
renames the section to that version ([Changelogs](../../docs/extensions.md#changelogs)).

## Unreleased

### Added

- An experimental build with `-tags blood` ranks vectors 3 to 8 times as fast, in [Blood](https://github.com/anomalyco/blood). See **Faster ranking with Blood** in the [README](README.md).

### Changed

- What search decides (which files are read, pages and records as text, how documents are cut into chunks, how results rank, when a source is read again) is now written in Blood. Web pages become text about 2.5 times as fast. On 32-bit ARM, s390x and ppc64le it is 30 to 90 times slower than on amd64 and arm64, which shows on documents of a MB or more.

### Fixed

- Text from web pages no longer has a space wherever a tag starts or ends: `un<b>believ</b>able` was three words and `see <a>go.dev</a>.` ended in ` .`, so searches missed them.
- Links from results reach their section for headings with links, tags, `a - b`, repeats or no letters: the `#anchor` now follows the rule PocketOne's Pages uses.
- `# C#` is the heading "C#", not "C". Headings indented by up to three spaces count, and a code block only ends at a line that can close it, so a `# comment` in one that shows Markdown isn't a heading.
- A Markdown heading underlined with `===` or `---` starts a section, and so does one in a quote. A `# line` inside an HTML comment no longer does.
- Documents added before keep their old text and anchors until they change. **Refresh** a source to have the fixes at once.
- Changing the embedding model while documents are being embedded or added no longer leaves some of them on the old model, where searches by meaning didn't find them, or failed with the old model's error. If that happened to you, choose another model and then yours again.
- A model you set while the first one was being picked automatically is kept.
- If changing the model fails half way, trying again finishes it.
- A Markdown document with very many headings of the same name is added in seconds. Before, it kept the server busy for minutes.

## 0.2.1 (2026-12-27)

### Added

- **AI → Search** in [Superdash](../superdash/README.md): make buckets and set their limits, add and refresh sources, read any document with its chunks, cost and error, and change the embedding model.
- **Try it** searches your buckets or chats with a model that answers from them. **Random passages** shows what `$llm.search.sample` returns.

### Changed

- In PocketBase's dashboard, **Search** and **Try it** are under **AI** in the header. **Settings → Extensions → Search** links there.

### Fixed

- Changing the embedding model in the dashboard works when there's content to embed again, and a source whose chunks failed to embed says how many failed.

## 0.2.0 (2026-12-24)

### Upgrading

- Search moved in the dashboard, from its own item in the top menu to **Settings → Extensions → Search**. Update bookmarks: addresses that start with `#/search` are gone.
- The cron job `__pocketoneLlmSearchRefresh__` is now `__p1_ext_llm-search_refresh__`. If a script of yours runs it by name, use the new name.

### Changed

- Search is one page with tabs: **Buckets**, **Try a search**, **Try a chat** and **Embedding model**. The two tests show what your app's searches and AI answers get from your buckets.
- Changing the embedding model asks in the dashboard's own dialog, and says your AI provider may charge for embedding everything again.
- With no embedding model to choose from, the page says so and links to where a provider is added. It also names any provider that didn't list its models, and why.

### Fixed

- In search results and a bucket's documents, a link to a record opens that record. It only opened the collection.

## 0.1.1 (2026-12-20)

- Its token scopes are `llm_search` and `llm_search:read` (were `search` and `search:read`); `llm_search` also covers the reads.

### Fixed

- Stopping or restarting an app while it embedded documents could read its closed database and crash the process (every instance on a multisite host). The embedding worker and source reads now stop with the app, and the app waits for them before closing its databases.
- A document replaced while its earlier version was being embedded is no longer marked failed when that earlier embedding fails: the error belonged to the old text, and the new version embeds as usual.

## 0.1.0 (2026-11-24)

### Added

- `$llm.search.sample({ buckets, count, prefix })` (`sample` in `llm.search/v1`): chunks picked at random from a bucket, with no query and nothing embedded, to draw material from (a story topic nobody has asked about, say).
- LLM Search (`ext/llm-search`, contract `llm.search/v1`, `$llm.search` in page code): named buckets of content an app searches by meaning. An app makes the bucket it needs with `$llm.search.ensure({ name, description })`; admins fill it on the dashboard's new **Search** screen with sources, each one tracked unit: files, folders and zips they drop, pasted text, web pages and Git repositories (read again every hour, day or week), and collections (kept in sync as records are saved and deleted). Adding a source of the same name replaces it; unchanged files cost nothing, missing ones are removed, and identical content anywhere in the app is embedded once. Every bucket uses the app's one embedding model, picked automatically from Settings → LLM and changeable on the screen (everything re-embeds in the background, with progress shown). `await $llm.search.searchAsync({ query, buckets, viewer })` ranks across buckets by meaning and keywords together; `viewer` applies collections' view rules. `enrich` on `$llm` calls adds the best passages to the prompt. `$llm.search.addFolder({ bucket, path, include, exclude, url })` adds a folder of the app's own files on the server (your docs pages, say), read again every five minutes; with `url: "/docs/{path}"` each result's `url` links to its page and section (`/docs/guides/install#macos`).

