; 脚本：没写 type 或不认识的当 JavaScript，JSON 和模板听后面两条
(script_element
  (raw_text) @injection.content
  (#set! injection.language "javascript"))

(script_element
  (start_tag
    (attribute
      (attribute_name) @_name
      (quoted_attribute_value (attribute_value) @_type)))
  (raw_text) @injection.content
  (#eq? @_name "type")
  (#match? @_type "json|importmap")
  (#set! injection.language "json"))

(script_element
  (start_tag
    (attribute
      (attribute_name) @_name
      (quoted_attribute_value (attribute_value) @_type)))
  (raw_text) @injection.content
  (#eq? @_name "type")
  (#match? @_type "^text/(x-)?(handlebars|template|html|ng-template)")
  (#set! injection.language "html"))

(style_element
  (raw_text) @injection.content
  (#set! injection.language "css"))

; 标签上直接写的事件和样式
(attribute
  (attribute_name) @_name
  (quoted_attribute_value (attribute_value) @injection.content)
  (#match? @_name "^on[a-z]+$")
  (#set! injection.language "javascript"))
(attribute
  (attribute_name) @_name
  (quoted_attribute_value (attribute_value) @injection.content)
  (#eq? @_name "style")
  (#set! injection.language "css")
  (#set! injection.before "a{")
  (#set! injection.after "}"))
