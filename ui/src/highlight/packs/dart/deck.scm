; 在官方规则后面，优先
["await" "case" "catch" "continue" "default" "do" "else" "finally" "for" "if" "return" "switch" "throw" "try" "while" "yield" (break_builtin) (rethrow_builtin) (assert_builtin)] @keyword.control
(void_type) @type
(enum_constant name: (identifier) @constant)
((identifier) @function . (selector . (argument_part)))
((selector [(unconditional_assignable_selector (identifier) @function) (conditional_assignable_selector (identifier) @function)]) . (selector (argument_part)))
((unconditional_assignable_selector (identifier) @function) . (selector (argument_part)))
((unconditional_assignable_selector (identifier) @function) . (argument_part))
((identifier) @type (#match? @type "^_?[A-Z].*[a-z]"))
(named_argument (label (identifier) @property))
(annotation name: (identifier) @attribute)
[(function_signature name: (identifier) @definition) (getter_signature name: (identifier) @definition) (setter_signature name: (identifier) @definition)
 (constructor_signature name: (identifier) @definition) (constant_constructor_signature (identifier) @definition) (class_definition name: (identifier) @definition) (mixin_declaration (identifier) @definition)
 (enum_declaration name: (identifier) @definition) (extension_declaration name: (identifier) @definition)]
