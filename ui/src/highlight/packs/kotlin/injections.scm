; /** 开头的注释里还有 @param 这类标记
((multiline_comment) @injection.content
  (#match? @injection.content "^/\\*\\*")
  (#set! injection.language "doccomment"))
