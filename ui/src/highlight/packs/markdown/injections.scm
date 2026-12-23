; 一段文字里的粗体、链接、行内代码是另一种语法
((inline) @injection.content (#set! injection.language "markdown-inline"))
((atx_heading (inline) @injection.content) (#set! injection.language "markdown-inline"))
((setext_heading (paragraph (inline) @injection.content)) (#set! injection.language "markdown-inline"))
((pipe_table_cell) @injection.content (#set! injection.language "markdown-inline"))

(fenced_code_block
  (info_string (language) @injection.language)
  (code_fence_content) @injection.content)

((html_block) @injection.content (#set! injection.language "html"))
((minus_metadata) @injection.content (#set! injection.language "yaml"))
((plus_metadata) @injection.content (#set! injection.language "toml"))
