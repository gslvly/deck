; PHP 的标签后面先写类型
((tagged (tag) @_tag (subject) @type) (#match? @_tag "^@(global|param|property(-(read|write))?|return|throws|var)$"))
