; 在官方规则后面，优先
(CharData) @text
(CDSect [(CDStart) (CData) "]]>"] @string)
[(XMLDecl [(VersionNum) (EncName) "'" "\""] @string)]
(SystemLiteral) @string
[(EntityRef) (CharRef)] @escape
