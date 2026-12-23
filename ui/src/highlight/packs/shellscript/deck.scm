(comment) @comment
[(string) (raw_string) (ansi_c_string) (translated_string) (heredoc_body) (heredoc_start) (heredoc_end) (regex)] @string
(string [(simple_expansion) (expansion) (command_substitution) (arithmetic_expansion)] @none)
(heredoc_body [(simple_expansion) (expansion) (command_substitution)] @none)
(number) @number
["case" "do" "done" "elif" "else" "esac" "fi" "for" "if" "in" "select" "then" "until" "while"] @keyword.control
["function" "declare" "typeset" "export" "readonly" "local" "unset"] @keyword
(command name: (command_name) @function)
((command name: (command_name) @keyword.control) (#match? @keyword.control "^(return|break|continue|exit)$"))
([(command argument: (word) @property) (command argument: (concatenation . (word) @property))] (#match? @property "^-"))
(test_operator) @property
(function_definition name: (word) @definition)
