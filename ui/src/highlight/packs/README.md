# 语言包

每种语言一个目录：`grammar.wasm` 是语法，`official*.scm` 是官方颜色规则（原样，不改；没有就是自己写的更短），`deck.scm` 是自己写的，把词归到 `../theme.ts` 那十来类里，`injections.scm` 是哪里嵌着别的语言（自己写的）。
在 `../languages.ts` 登记后就能用。许可证原文在各目录的 `LICENSE`；只收 MIT、Apache、Unlicense、ISC、BSD。

| 语言 | 来源 | 版本 | 许可证 | wasm 怎么来的 |
| --- | --- | --- | --- | --- |
| c | npm `tree-sitter-c`，`grammar.js` 里加了 `macro_line`（独占一行、没有分号的宏），配 `scanner.c` | 0.24.1 | MIT | `tools/build-own.sh` |
| cmacro（`#define` 的内容，C、C++ 都用） | 自己写的 `grammar.js` | | 自有代码 | `tools/build-own.sh` |
| cpp | npm `tree-sitter-cpp`（规则接在 c 的后面） | 0.23.4 | MIT | 包里自带 |
| csharp | npm `tree-sitter-c-sharp` | 0.25.0 | MIT | 包里自带 |
| dart | github `UserNobody14/tree-sitter-dart` | 0038280b774b65c1b89ba7fec50624d8baed9fe1 | MIT | `tools/build-own.sh`，先打 `dart/grammar.patch` |
| doccomment（嵌在 C#、Dart、Java、Kotlin、PHP 的注释里） | 自己写的 `grammar.js` |  | 自有代码 | `tools/build-own.sh` |
| graphql | github `bkegley/tree-sitter-graphql` | 5e66e961eee421786bdda8495ed1db045e06b5fe | MIT | `tools/build-grammar.sh` |
| groovy | github `murtaza64/tree-sitter-groovy`；`official.scm` 删掉了注释内部的几条 | 2a6ddd558b6aa39c5b77d8db9fe9baf817486b2c | MIT | `tools/build-own.sh`，先打 `groovy/grammar.patch` |
| java | npm `tree-sitter-java` | 0.23.5 | MIT | 包里自带 |
| kotlin | github `fwcd/tree-sitter-kotlin` | d6af96d2e23ef0a8ff5ab512864378cf08fba311 | MIT | `tools/build-grammar.sh` |
| php | npm `tree-sitter-php` | 0.24.2 | MIT | 包里自带 |
| proto | github `coder3101/tree-sitter-proto` | d3bef82b0049d92d7f2f2b05870ff9b13c7f9eae | MIT | `tools/build-grammar.sh` |
| rust | npm `tree-sitter-rust` | 0.24.0 | MIT | 包里自带 |
| swift | github `alex-pinkus/tree-sitter-swift` | 722a65a4e1d504534a7dde2053cf6d98e746d9b3 | MIT | `tools/build-own.sh`，仓库没带生成好的 C |
| css | npm `tree-sitter-css` | 0.25.0 | MIT | 包里自带 |
| go | npm `tree-sitter-go` | 0.25.0 | MIT | 包里自带 |
| javascript | npm `tree-sitter-javascript` | 0.25.0 | MIT | 包里自带 |
| scss | 自己写的 `grammar.js`、`scanner.c`，做法和 less 一样 | | 自有代码 | `tools/build-own.sh` |
| typescript | npm `tree-sitter-typescript` | 0.23.2 | MIT | 包里自带 |
| diff | github `tree-sitter-grammars/tree-sitter-diff` | ada384ac7bfc1307f32de474620120add29998fb | MIT | `tools/build-grammar.sh` |
| html | npm `tree-sitter-html` | 0.23.2 | MIT | 包里自带 |
| jsdoc（嵌在 JS、TS 的注释里） | npm `tree-sitter-jsdoc` | 0.25.0 | MIT | 包里自带 |
| jsx | 和 javascript 用同一份 | | | |
| less | 自己写的 `grammar.js`、`scanner.c` | | 自有代码 | `tools/build-own.sh` |
| markdown、markdown-inline | npm `@tree-sitter-grammars/tree-sitter-markdown` | 0.3.2 | MIT | `tools/build-grammar.sh`，一份管段落，一份管行内 |
| sql | 自己写的 `grammar.js`，关键字表从 `microsoft/vscode-mssql`（MIT）整理 | | 自有代码 | `tools/build-own.sh` |
| tsx | npm `tree-sitter-typescript` | 0.23.2 | MIT | 包里自带 |
| xml | npm `@tree-sitter-grammars/tree-sitter-xml` | 0.7.0 | MIT | `tools/build-grammar.sh`，先把 `common/scanner.h` 拷进 `src/`、改掉引用路径 |
| vue | github `tree-sitter-grammars/tree-sitter-vue` | ce8011a414fdf8091f4e4071752efc376f4afb08 | MIT | `tools/build-grammar.sh` |
| bat | 自己写的 `grammar.js`，命令名单从 `mmims/language-batchfile`（MIT）整理 | | 自有代码 | `tools/build-own.sh` |
| docker、dotenv、ini、make、nginx、properties | 自己写的 `grammar.js` | | 自有代码 | `tools/build-own.sh` |
| json | 在 npm `tree-sitter-json` 的 `grammar.js` 上改，多认 JSON5 | 0.24.8 | MIT | `tools/build-own.sh` |
| lua | npm `@tree-sitter-grammars/tree-sitter-lua` | 0.4.1 | MIT | 包里自带 |
| luadoc（嵌在 Lua 的注释里） | 自己写的 `grammar.js` | | 自有代码 | `tools/build-own.sh` |
| powershell | npm `tree-sitter-powershell` | 0.26.6 | MIT | 包里自带 |
| python | npm `tree-sitter-python` | 0.25.0 | MIT | 包里自带 |
| ruby | npm `tree-sitter-ruby` | 0.23.1 | MIT | 包里自带 |
| shellscript | npm `tree-sitter-bash` | 0.25.1 | MIT | 包里自带 |
| toml | npm `@tree-sitter-grammars/tree-sitter-toml` | 0.7.0 | MIT | 包里自带 |
| yaml | npm `@tree-sitter-grammars/tree-sitter-yaml` | 0.7.1 | MIT | 包里自带 |

解析用的 `web-tree-sitter` 0.27.3 也是 MIT，从 npm 装。

## 加一种语言

1. 文件放进 `packs/<语言>/`，在 `../languages.ts` 登记，来源记到上面的表。
2. `deck.scm` 只管归类：官方规则够用就不写，缺了才补。标点不用管，没归类的会自动变暗；整段正文归 `@text`，里面的标点就不变。所有语言同类词同一类：正在定义的名字 `@definition`，控制流程 `@keyword.control`，其余关键字 `@keyword`，字面量 `@number`、`@constant`。
3. 在 `test/samples/` 放一个小样例，常见的写法都带上。
4. 在 `ui/` 下跑 `npm run snapshots <样例名>` 生成快照，**逐行看一遍**每个词的分类对不对，错了就改规则重来，别把错的存成标准。
5. 改了规则以后测试会报哪一行变了；是有意改的就重存，再看一遍 diff。看别的文件用 `node tools/snapshot.mts <文件>`。
