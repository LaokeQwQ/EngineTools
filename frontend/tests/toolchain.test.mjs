import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import {createRequire} from 'node:module'
import {fileURLToPath} from 'node:url'
import {build} from 'vite'

const require = createRequire(import.meta.url)
const testsDir = path.dirname(fileURLToPath(import.meta.url))
const frontendRoot = path.resolve(testsDir, '..')

test('postcss works with overridden nanoid 6.x for anonymous CSS input IDs', () => {
  const nanoidPkg = require('nanoid/package.json')
  assert.match(nanoidPkg.version, /^6\./)

  const postcss = require('postcss')
  const root = postcss.parse('.engine-tools-test { color: #fff; }')
  assert.match(root.source.input.id, /^<input css [A-Za-z0-9_-]{6}>$/)
})

test('@vue/compiler-sfc compiles App.vue, HelloWorld.vue, and TS script-setup macros cleanly', () => {
  const compilerSfc = require('@vue/compiler-sfc')

  for (const relPath of ['src/App.vue', 'src/components/HelloWorld.vue']) {
    const absPath = path.join(frontendRoot, relPath)
    const source = fs.readFileSync(absPath, 'utf8')
    const {descriptor, errors} = compilerSfc.parse(source, {filename: absPath})
    assert.equal(errors.length, 0, `${relPath} parse errors: ${errors.map(String).join('; ')}`)

    const id = `test-${path.basename(relPath)}`
    const script = compilerSfc.compileScript(descriptor, {id})
    assert.ok(script.content.length > 0, `${relPath} compiled script should be non-empty`)

    const template = compilerSfc.compileTemplate({
      source: descriptor.template.content,
      filename: absPath,
      id,
      compilerOptions: {bindingMetadata: script.bindings},
    })
    assert.equal(template.errors.length, 0, `${relPath} template errors: ${template.errors.map(String).join('; ')}`)
    assert.ok(template.code.length > 0, `${relPath} compiled template should be non-empty`)

    for (const style of descriptor.styles) {
      const compiledStyle = compilerSfc.compileStyle({
        source: style.content,
        filename: absPath,
        id: `data-v-${id}`,
        scoped: Boolean(style.scoped),
      })
      assert.equal(compiledStyle.errors.length, 0, `${relPath} style errors: ${compiledStyle.errors.map(String).join('; ')}`)
    }
  }

  // Regression guard: ensure @babel/parser AST stays compatible with Vue 3.5's
  // type-based defineProps/defineEmits/defineModel extraction (Babel 8 renames
  // typeParameters -> typeArguments and silently drops these declarations).
  const tsSfc = `<script setup lang="ts">
const props = withDefaults(defineProps<{ title: string; count?: number }>(), { count: 0 })
const emit = defineEmits<{ select: [id: number] }>()
const model = defineModel<string>({ default: '' })
</script>
<template><div>{{ props.title }} {{ model }}</div></template>`

  const parsed = compilerSfc.parse(tsSfc, {filename: 'ts-macros.vue'})
  assert.equal(parsed.errors.length, 0)
  const compiled = compilerSfc.compileScript(parsed.descriptor, {id: 'ts-macros'})
  assert.match(compiled.content, /title:\s*\{\s*type:\s*String,\s*required:\s*true\s*\}/)
  assert.match(compiled.content, /count:\s*\{\s*type:\s*Number,\s*required:\s*false,\s*default:\s*0\s*\}/)
  assert.match(compiled.content, /"select"/)
  assert.match(compiled.content, /"modelValue":\s*\{\s*type:\s*String/)
})

test('vite production build succeeds with rolldown 1.5.x', async () => {
  const rolldownPkg = require('rolldown/package.json')
  assert.match(rolldownPkg.version, /^1\.5\./)

  const result = await build({
    root: frontendRoot,
    logLevel: 'silent',
    build: {
      write: false,
    },
  })

  const outputs = Array.isArray(result) ? result.flatMap(r => r.output) : result.output
  assert.ok(outputs.some(item => item.fileName === 'index.html'), 'index.html should be emitted')
  assert.ok(outputs.some(item => item.fileName.endsWith('.js') && item.code?.length > 0), 'JS bundle should be emitted')
  assert.ok(outputs.some(item => item.fileName.endsWith('.css') && item.source?.length > 0), 'CSS bundle should be emitted')
})
