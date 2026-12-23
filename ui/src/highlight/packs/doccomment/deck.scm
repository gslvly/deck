; Java、Kotlin、Dart、C# 共用，PHP 在后面再加 php.scm
(tag) @keyword
((tagged (tag) @_tag . (subject) @property) (#match? @_tag "^@(param|property)$"))
((tagged (tag) @_tag . (subject) @type) (#match? @_tag "^@(throws|exception|see|link)$"))
(member) @function
[(code) (line)] @property
((reference) @property (#match? @property "\\w"))
(name) @keyword
(key) @property
(value) @string
