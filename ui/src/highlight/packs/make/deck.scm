(comment) @comment
(assignment (head) @property)
(define (head) @definition)
(directive (head) @property)
(rule (head) @definition)
(keyword) @keyword
((keyword) @keyword.control (#match? @keyword.control "^(if|else|endif)"))
(prefix) @keyword
(reference) @none
(function) @function
(automatic) @constant
(continuation) @escape
