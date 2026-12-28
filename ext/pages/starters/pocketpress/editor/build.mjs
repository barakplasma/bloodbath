// Builds the editor: node editor/build.mjs, with Node 20 or later. It writes editor.js, editor.css and editor.licenses.txt
// for each dashboard, which are committed: the app itself needs no build. Superdash's are in pb_pages/_superdash/media/, with
// media.js, and those of PocketBase's own dashboard in pb_hooks/pocketpress/classic/.
// The packages are installed in a temporary folder, because everything in this kit ends up in new projects.
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = fileURLToPath(new URL('.', import.meta.url)), out = join(here, '../pb_pages/_superdash/media'), classic = join(here, '../pb_hooks/pocketpress/classic')
const lock = readFileSync(join(here, 'package-lock.json'))
const work = join(tmpdir(), 'pocketpress-editor-' + createHash('sha256').update(lock).digest('hex').slice(0, 12))

if (!existsSync(join(work, 'done'))) {
  console.log(`Installing the packages in ${work}`)
  mkdirSync(work, { recursive: true })
  for (const file of ['package.json', 'package-lock.json']) cpSync(join(here, file), join(work, file))
  const { status } = spawnSync('npm', ['ci', '--ignore-scripts', '--no-audit', '--no-fund'], { cwd: work, stdio: 'inherit', shell: process.platform === 'win32' })
  if (status) process.exit(status)
  writeFileSync(join(work, 'done'), '')
}

const { build } = await import(pathToFileURL(join(work, 'node_modules/esbuild/lib/main.js')).href)
const options = {
  absWorkingDir: work,
  nodePaths: [join(work, 'node_modules')],
  bundle: true,
  minify: true,
  format: 'iife',
  target: 'es2022',
  charset: 'utf8',
  legalComments: 'none',
  banner: { js: '/* PocketPress. Built by editor/build.mjs, don\'t edit. Licenses of the packages in it: editor.licenses.txt */' },
  metafile: true,
  logLevel: 'info',
}
const made = [
  await build({ ...options, entryPoints: { editor: join(here, 'src/index.js'), media: join(here, 'src/media.js') }, outdir: out }),
  await build({ ...options, entryPoints: { editor: join(here, 'src/classic.js') }, format: 'esm', outdir: classic }),
]
for (const outdir of [out, classic]) await build({ entryPoints: [join(here, 'src/editor.css')], outdir, minify: true, target: 'es2022', logLevel: 'info' })

// The license of every package that ended up in the files
const allowed = ['MIT', 'ISC', 'BSD-2-Clause', 'BSD-3-Clause', 'Apache-2.0']
const names = new Set()
for (const o of made.flatMap((m) => Object.values(m.metafile.outputs))) {
  for (const [file, { bytesInOutput }] of Object.entries(o.inputs)) {
    const name = file.match(/.*node_modules\/((?:@[^/]+\/)?[^/]+)\//)?.[1]
    if (name && bytesInOutput) names.add(name)
  }
}
let text = 'The packages in editor.js and media.js, and their licenses.\n'
for (const name of [...names].sort()) {
  const dir = join(work, 'node_modules', name), { version, license } = JSON.parse(readFileSync(join(dir, 'package.json')))
  if (!allowed.includes(license)) throw new Error(`${name} has the license ${license}`)
  const file = readdirSync(dir).find((f) => /^licen[cs]e/i.test(f))
  if (!file) throw new Error(`${name} has no license file`)
  text += `\n${'-'.repeat(80)}\n${name} ${version} (${license})\n\n${readFileSync(join(dir, file), 'utf8').trim()}\n`
}
for (const dir of [out, classic]) writeFileSync(join(dir, 'editor.licenses.txt'), text)
console.log(`${names.size} packages: ${[...names].sort().join(', ')}`)
