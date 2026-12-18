import { h } from 'vue'
import { MAX_COLORED, yamlColors } from '../lib/yaml'

// Coloured YAML, to be placed in a <pre>. The colours are in base.css.
export default function YamlText({ text }) {
  if (text.length > MAX_COLORED) return text
  return yamlColors(text).map(([type, s]) => (type ? h('span', { class: `y-${type}` }, s) : s))
}
YamlText.props = ['text']
