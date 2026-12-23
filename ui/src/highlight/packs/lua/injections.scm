; 带标记的文档注释
((comment) @injection.content
  (#match? @injection.content "^---[ \t]*(\\||@(alias|async|cast|class|deprecated|diagnostic|enum|field|generic|meta|module|nodiscard|operator|overload|package|param|private|protected|return|see|type|vararg|version)([^a-z]|$))")
  (#set! injection.language "luadoc"))
