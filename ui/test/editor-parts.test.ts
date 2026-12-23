import assert from 'node:assert/strict'
import { test } from 'node:test'
import { indentOf } from '../src/indent.ts'
import { languageOf } from '../src/syntax.ts'

test('认出文件用的缩进', () => {
  const cases: [string, string][] = [
    ['', '  '],
    ['a\nb\n', '  '],
    ['a {\n  b {\n    c\n  }\n}\n', '  '],
    ['class A {\n    int x;\n    void f() {\n        x = 1;\n    }\n}\n', '    '],
    ['a:\n\tb\n\t\tc\n', '\t'],
    ['/**\n * 说明\n * 说明\n */\nclass A {\n    int x;\n}\n', '    '],
  ]
  for (const [text, want] of cases) assert.equal(indentOf(text), want, JSON.stringify(text))
})

test('按文件名认语言', () => {
  const cases = {
    '/a/B.TS': 'typescript', '/a/x.vue': 'vue', '/a/Dockerfile': 'docker', '/a/Dockerfile.dev': 'docker', '/a/.env.local': 'dotenv',
    '/a/pom.xml': 'xml', '/a/go.mod': 'go', '/a/nginx.conf': 'nginx', '/a.js/noext': '', '/a/x.constructor': '', '/a/x.txt': '',
  }
  for (const [path, want] of Object.entries(cases)) assert.equal(languageOf(path), want, path)
})
