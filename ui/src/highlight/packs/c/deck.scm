; 在官方规则后面，优先。C++ 也用
["break" "case" "continue" "default" "do" "else" "for" "goto" "if" "return" "switch" "while"] @keyword.control
[(type_qualifier) (storage_class_specifier)] @keyword
"defined" @keyword
[(true) (false)] @constant
(char_literal) @string
(escape_sequence) @escape
(function_declarator declarator: (identifier) @definition)
(preproc_function_def name: (identifier) @definition)
[
  (struct_specifier name: (type_identifier) @definition body: (_))
  (union_specifier name: (type_identifier) @definition body: (_))
  (enum_specifier name: (type_identifier) @definition body: (_))
  (type_definition declarator: (type_identifier) @definition)
]
