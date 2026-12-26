// node models/build.mjs [names] : makes src/themes/heroes/models/*.bin from the figures here.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { build, pack } from './mesh.mjs'

const here = path.dirname(fileURLToPath(import.meta.url)), out = path.join(here, '../src/themes/heroes/models')
fs.mkdirSync(out, { recursive: true })
const names = process.argv.slice(2).length ? process.argv.slice(2) : fs.readdirSync(path.join(here, 'figures')).map(f => f.replace('.mjs', ''))
for (const name of names) {
    const start = Date.now(), { default: make } = await import('./figures/' + name + '.mjs'), made = build(make()), data = pack(made)
    fs.writeFileSync(path.join(out, name + '.bin'), data)
    console.log(name.padEnd(10), String(made.I.length / 3).padStart(6), 'треугольников', String(made.V.length).padStart(6), 'точек', String(Math.round(data.length / 1024)).padStart(4), 'КБ', ((Date.now() - start) / 1000).toFixed(1) + ' с', process.env.PARTS ? made.parts.map(p => p.join(':')).join(' ') : '')
}
