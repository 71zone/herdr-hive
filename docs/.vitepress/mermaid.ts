import { renderMermaidSVG } from 'beautiful-mermaid'
import type { MarkdownRenderer } from 'vitepress'

// Turns ```mermaid fences into inline SVG at build time, so pages need no
// client-side renderer. The library's <style> block (a Google Fonts @import,
// a fixed font and its derived colour variables) and the colours it writes on
// the <svg> tag are removed: custom.css defines them on .mermaid-diagram from
// the VitePress theme variables, so light and dark mode switch with the site.
// A Vue template also drops a <style> tag, so it could not stay inline anyway.
const styleBlock = /<style>[\s\S]*?<\/style>\n?/
const openTagStyle = /(<svg [^>]*?) style="[^"]*"/

export function toInlineSvg(source: string): string {
  const svg = renderMermaidSVG(source, { transparent: true })
  if (!styleBlock.test(svg) || !openTagStyle.test(svg)) {
    throw new Error('beautiful-mermaid output changed: no <style> block or <svg style> to replace')
  }
  return svg.replace(styleBlock, '').replace(openTagStyle, '$1')
}

export function mermaidSvg(md: MarkdownRenderer): void {
  const fence = md.renderer.rules.fence!
  md.renderer.rules.fence = (tokens, idx, options, env, self) => {
    const token = tokens[idx]
    if (token.info.trim() !== 'mermaid') return fence(tokens, idx, options, env, self)
    return `<div class="mermaid-diagram" v-pre>${toInlineSvg(token.content)}</div>\n`
  }
}
