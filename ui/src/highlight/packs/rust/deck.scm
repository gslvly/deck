; 在官方规则后面，优先
["await" "break" "continue" "else" "for" "if" "in" "loop" "match" "return" "while" "yield"] @keyword.control
(impl_item "for" @keyword)
(lifetime (identifier) @type)
(token_tree (identifier) @function . (token_tree "("))
((identifier) @type (#match? @type "^[A-Z]"))
((identifier) @constant (#match? @constant "^[A-Z][A-Z\\d_]+$"))
(enum_variant name: (identifier) @constant)
[(function_item name: (identifier) @definition) (function_signature_item name: (identifier) @definition) (struct_item name: (type_identifier) @definition)
 (enum_item name: (type_identifier) @definition) (union_item name: (type_identifier) @definition) (trait_item name: (type_identifier) @definition)
 (type_item name: (type_identifier) @definition) (mod_item name: (identifier) @definition) (macro_definition name: (identifier) @definition)]
