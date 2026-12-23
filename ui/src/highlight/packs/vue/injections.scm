; 脚本：没写 lang 当 JavaScript，写了的听后面那条
(script_element
  (raw_text) @injection.content
  (#set! injection.language "javascript"))

(script_element
  (start_tag
    (attribute
      (attribute_name) @_name
      (quoted_attribute_value (attribute_value) @injection.language)))
  (raw_text) @injection.content
  (#eq? @_name "lang"))

; 样式：同上，默认 CSS
(style_element
  (raw_text) @injection.content
  (#set! injection.language "css"))

(style_element
  (start_tag
    (attribute
      (attribute_name) @_name
      (quoted_attribute_value (attribute_value) @injection.language)))
  (raw_text) @injection.content
  (#eq? @_name "lang"))

; 模板里的表达式。补上括号，{ a: 1 } 才会当成对象
(interpolation
  (raw_text) @injection.content
  (#set! injection.language "typescript")
  (#set! injection.before "(")
  (#set! injection.after ")"))

(directive_attribute
  (quoted_attribute_value (attribute_value) @injection.content)
  (#set! injection.language "typescript")
  (#set! injection.before "(")
  (#set! injection.after ")"))

; 事件里可以写好几句，不能补括号
(directive_attribute
  "@"
  (quoted_attribute_value (attribute_value) @injection.content)
  (#set! injection.language "typescript"))

(directive_attribute
  (directive_name) @_name
  (quoted_attribute_value (attribute_value) @injection.content)
  (#eq? @_name "v-on")
  (#set! injection.language "typescript"))

; 插槽收到的参数
(directive_attribute
  "#"
  (quoted_attribute_value (attribute_value) @injection.content)
  (#set! injection.language "typescript")
  (#set! injection.before "(")
  (#set! injection.after ") => 0"))

(directive_attribute
  (directive_name) @_name
  (quoted_attribute_value (attribute_value) @injection.content)
  (#eq? @_name "v-slot")
  (#set! injection.language "typescript")
  (#set! injection.before "(")
  (#set! injection.after ") => 0"))

; 标签上直接写的样式
(attribute
  (attribute_name) @_name
  (quoted_attribute_value (attribute_value) @injection.content)
  (#eq? @_name "style")
  (#set! injection.language "css")
  (#set! injection.before "a{")
  (#set! injection.after "}"))
