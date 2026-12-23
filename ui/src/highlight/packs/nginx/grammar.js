// nginx 配置的语法，自己写的。现成的那份把指令名一个个列死，碰到 map 和不认识的写法就报错
module.exports = grammar({
  name: 'nginx',
  extras: ($) => [/\s/, $.comment],
  word: ($) => $.word,
  rules: {
    document: ($) => repeat($._item),
    _item: ($) => choice($.directive, $.location, $.table, $.lua, ';'),
    comment: () => /#[^\n]*/,
    directive: ($) => seq(field('name', $.word), repeat($._value), choice(';', $.block)),
    block: ($) => seq('{', repeat($._item), '}'),
    location: ($) => seq('location', optional($.modifier), $.pattern, $.block),
    modifier: () => choice('=', '~', '~*', '^~'),
    pattern: ($) => repeat1($._value),
    // 里面不是指令，是一行行对照
    table: ($) => seq(field('name', choice('map', 'geo', 'types', 'split_clients', 'charset_map')), repeat($._value), '{', repeat($.entry), '}'),
    entry: ($) => seq(repeat1($._value), ';'),
    lua: ($) => seq(field('name', alias(/[a-z_]+_by_lua_block/, $.word)), repeat($.word), '{', optional($.lua_code), '}'),
    lua_code: ($) => repeat1($._lua_piece),
    _lua_piece: ($) => choice(
      token(prec(1, /--\[\[([^\]]|\][^\]])*\]\]/)), token(/--[^\n]*/), token(prec(1, /"([^"\\\n]|\\.)*"|'([^'\\\n]|\\.)*'/)), /[^\s{}"'-]+/, /["'-]/,
      seq('{', repeat($._lua_piece), '}'),
    ),
    _value: ($) => choice($.word, $.regex, $.variable, $.string, '$'),
    // 词中间可以有引号和井号；前面接着变量也算新的一段
    word: () => /([^\s;{}"'$\\#]|\\[^\n])([^\s;{}$\\]|\\[^\n])*/,
    regex: () => token(prec(1, /\^([^\s;{}"'$\\]|\\[^\n])*\$/)),
    variable: ($) => seq('$', choice($.name, seq(token.immediate('{'), $.name, token.immediate('}')))),
    name: () => token.immediate(prec(2, /[0-9A-Za-z_]+/)),
    string: ($) => choice(
      seq('"', repeat(choice($.escape, $.variable, '$', token.immediate(prec(1, /[^"\\$]+|\\[^"'\\nt]/)))), token.immediate(prec(2, '"'))),
      seq("'", repeat(choice($.escape, $.variable, '$', token.immediate(prec(1, /[^'\\$]+|\\[^"'\\nt]/)))), token.immediate(prec(2, "'"))),
    ),
    escape: () => token.immediate(prec(1, /\\["'\\nt]/)),
  },
})
