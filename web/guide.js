// Turns the Markdown in docs/ into the guide of the web app, one module per
// language. English is in docs/, Vietnamese in docs/vi/ under the same names.
// The build fails when the two do not have the same pages and headings, and
// when a link or an image leads nowhere.
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { Marked } from 'marked'

const root = fileURLToPath(new URL('..', import.meta.url))
const folders = { en: join(root, 'docs'), vi: join(root, 'docs/vi') }
const pages = ['introduction', 'how-it-works', 'using', 'assistants', 'configuring', 'integration', 'deployment', 'performance']
const repository = 'https://github.com/1112145/open-mdm/blob/main/'
const prefix = 'virtual:guide/'

const escape = (s) => s.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;')
// The address GitHub gives a heading.
const slug = (s) => s.toLowerCase().replace(/[^\p{L}\p{M}\p{N}\s_-]/gu, '').trim().replaceAll(' ', '-')

// The size of an image as attributes, so that the text does not jump when the
// image arrives.
function size(file) {
  const data = readFileSync(file)
  const [width, height] = file.endsWith('.png')
    ? [data.readUInt32BE(16), data.readUInt32BE(20)]
    : /viewBox="0 0 (\d+) (\d+)"/.exec(data.toString()).slice(1)
  return `width="${width}" height="${height}"`
}

function headings(file) {
  if (!existsSync(file)) throw new Error(`${relative(root, file)} is missing`)
  return new Marked()
    .lexer(readFileSync(file, 'utf8'))
    .filter((t) => t.type === 'heading')
    .map((t) => ({ level: t.depth, title: t.text, slug: slug(t.text) }))
}

function render(language, name, images) {
  const file = join(folders[language], `${name}.md`)
  const fail = (what) => {
    throw new Error(`${relative(root, file)}: ${what}`)
  }
  // Sections have the English address in every language, so that switching
  // the language keeps the place.
  const match = (page) => {
    const own = headings(join(folders[language], `${page}.md`))
    const english = headings(join(folders.en, `${page}.md`))
    const levels = (hs) => hs.map((h) => h.level).join()
    if (levels(own) !== levels(english)) fail(`the headings of ${page}.md differ from the English page`)
    return own.map((h, i) => ({ ...h, id: english[i].slug }))
  }
  const own = match(name)
  let next = 0

  function address(href) {
    if (/^https?:/.test(href)) return href
    const [path, section] = href.split('#')
    const page = path ? /^([\w-]+)\.md$/.exec(path)?.[1] : name
    if (page && pages.includes(page)) {
      const target = section && match(page).find((h) => h.slug === decodeURIComponent(section))
      if (section && !target) fail(`no heading for the link ${href}`)
      return `#/docs/${language}/${page}${target ? `#${target.id}` : ''}`
    }
    const target = join(dirname(file), path)
    if (!existsSync(target)) fail(`no file for the link ${href}`)
    return repository + relative(root, target)
  }

  const marked = new Marked({
    // Addresses in the examples are not links.
    tokenizer: { url: () => undefined },
    renderer: {
      heading({ tokens, depth }) {
        return `<h${depth} id="${own[next++].id}">${this.parser.parseInline(tokens)}</h${depth}>\n`
      },
      link({ href, tokens }) {
        return `<a href="${escape(address(href))}">${this.parser.parseInline(tokens)}</a>`
      },
      image({ href, text }) {
        const target = join(dirname(file), href)
        if (!existsSync(target)) fail(`no file for the image ${href}`)
        images.push(target)
        return `<img src="%image${images.length - 1}%" alt="${escape(text)}" ${size(target)}>`
      },
    },
  })
  const html = marked.parse(readFileSync(file, 'utf8')).replaceAll('<table>', '<div class="scroll"><table>').replaceAll('</table>', '</table></div>')
  return {
    name,
    title: own[0].title,
    sections: own.filter((h) => h.level === 2).map(({ id, title }) => ({ id, title })),
    html,
  }
}

/** @returns {import('vite').Plugin} */
export function guide() {
  return {
    name: 'guide',
    resolveId: (id) => (id.startsWith(prefix) ? `\0${id}` : undefined),
    load(id) {
      if (!id.startsWith(`\0${prefix}`)) return
      const language = id.slice(prefix.length + 1)
      for (const folder of Object.values(folders)) for (const p of pages) this.addWatchFile(join(folder, `${p}.md`))
      const images = []
      const content = JSON.stringify(pages.map((p) => render(language, p, images)))
      // The content security policy allows image files but no data: addresses.
      const imports = images.map((file, i) => `import image${i} from ${JSON.stringify(`${file}?no-inline`)}`)
      return `${imports.join('\n')}
const images = [${images.map((_, i) => `image${i}`).join()}]
export default JSON.parse(${JSON.stringify(content)}.replace(/%image(\\d+)%/g, (_, i) => images[i]))`
    },
  }
}
