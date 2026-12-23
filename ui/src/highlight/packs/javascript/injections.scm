; /** 开头的注释里，@param 这些另外染
((comment) @injection.content
  (#match? @injection.content "^/\\*\\*[^/]")
  (#set! injection.language "jsdoc"))
