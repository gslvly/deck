// Deck 加的：DECLARE_FOO(a, b) 这样独占一行、后面没有分号的宏。原来的语法会当成错误，把后面一大片都带坏
#include "tree_sitter/parser.h"

enum { MACRO_START, MACRO_ARG, NEVER };

void *tree_sitter_c_external_scanner_create(void) { return 0; }
void tree_sitter_c_external_scanner_destroy(void *p) { (void)p; }
unsigned tree_sitter_c_external_scanner_serialize(void *p, char *b) { (void)p; (void)b; return 0; }
void tree_sitter_c_external_scanner_deserialize(void *p, const char *b, unsigned n) { (void)p; (void)b; (void)n; }

static bool is_upper(int32_t c) { return (c >= 'A' && c <= 'Z') || c == '_'; }
static bool is_digit(int32_t c) { return c >= '0' && c <= '9'; }

// 走到和外面那个左括号配对的右括号跟前。参数里有花括号、分号就不是这种宏
static bool to_close(TSLexer *l, bool *empty) {
  *empty = true;
  for (int depth = 0; !l->eof(l); l->advance(l, false)) {
    int32_t c = l->lookahead;
    if (c == ')' && !depth--) return true;
    if (c == '(') depth++;
    if (c == '{' || c == '}' || c == ';' || c == '#') return false;
    if (c == '"' || c == '\'') {
      do {
        if (l->lookahead == '\\') l->advance(l, false);
        l->advance(l, false);
        if (l->eof(l) || l->lookahead == '\n') return false;
      } while (l->lookahead != c);
    }
    if (c != ' ' && c != '\t' && c != '\n' && c != '\r') *empty = false;
  }
  return false;
}

bool tree_sitter_c_external_scanner_scan(void *p, TSLexer *l, const bool *valid) {
  (void)p;
  if (valid[NEVER]) return false; // 正在出错恢复，别添乱
  bool empty;
  if (valid[MACRO_ARG]) {
    l->result_symbol = MACRO_ARG;
    return to_close(l, &empty) && !empty;
  }
  if (!valid[MACRO_START]) return false;
  while (l->lookahead == ' ' || l->lookahead == '\t' || l->lookahead == '\n' || l->lookahead == '\r') l->advance(l, true);
  l->mark_end(l);
  l->result_symbol = MACRO_START;
  // 名字全是大写，后面是括号
  if (!is_upper(l->lookahead)) return false;
  while (is_upper(l->lookahead) || is_digit(l->lookahead)) l->advance(l, false);
  if (l->lookahead != '(') return false;
  l->advance(l, false);
  if (!to_close(l, &empty)) return false;
  l->advance(l, false);
  while (l->lookahead == ' ' || l->lookahead == '\t' || l->lookahead == '\r') l->advance(l, false);
  if (!l->eof(l) && l->lookahead != '\n') return false;
  // 下一行得是新的一句，不是接着写的
  while (l->lookahead == ' ' || l->lookahead == '\t' || l->lookahead == '\n' || l->lookahead == '\r') l->advance(l, false);
  int32_t c = l->lookahead;
  return l->eof(l) || is_upper(c) || (c >= 'a' && c <= 'z') || c == '#' || c == '/' || c == '}';
}
