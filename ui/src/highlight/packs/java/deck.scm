; 在官方规则后面，优先
["assert" "break" "case" "catch" "continue" "default" "do" "else" "finally" "for" "if" "return" "switch" "throw" "try" "while" "yield"] @keyword.control
(super) @keyword
"@" @attribute
(field_access field: (identifier) @property)
((scoped_identifier name: (identifier) @type) (#match? @type "^[A-Z]"))
((identifier) @constant (#match? @constant "^_*[A-Z][A-Z\\d_]+$"))
(enum_constant name: (identifier) @constant)
[(method_declaration name: (identifier) @definition) (constructor_declaration name: (identifier) @definition) (class_declaration name: (identifier) @definition)
 (interface_declaration name: (identifier) @definition) (enum_declaration name: (identifier) @definition) (record_declaration name: (identifier) @definition)
 (annotation_type_declaration name: (identifier) @definition)]
