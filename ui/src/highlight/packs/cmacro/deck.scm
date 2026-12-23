(comment) @comment
(string) @string
(number) @number
(continuation) @escape
(member name: (word) @property)
(scope name: (word) @namespace)
(call name: [(word) (member name: (word))] @function)
((word) @constant (#match? @constant "^([A-Z][A-Z\\d_]*|true|false|nullptr)$"))
((word) @type (#match? @type "^(auto|bool|char(8_t|16_t|32_t)?|double|float|int|long|short|signed|unsigned|void|wchar_t|u?int(8|16|32|64|ptr)_t|s?size_t)$"))
((word) @keyword (#match? @keyword "^(alignas|alignof|asm|class|const|constexpr|decltype|defined|delete|enum|explicit|extern|friend|inline|namespace|new|noexcept|operator|override|private|protected|public|register|sizeof|static|static_assert|struct|template|this|typedef|typename|union|using|virtual|volatile)$"))
((word) @keyword.control (#match? @keyword.control "^(break|case|catch|continue|default|do|else|for|goto|if|return|switch|throw|try|while)$"))
