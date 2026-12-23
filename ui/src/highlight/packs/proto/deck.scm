; 在官方规则后面，优先
"returns" @keyword
"map" @type
(oneof (identifier) @definition)
[(message (message_name) @definition) (enum (enum_name) @definition) (service (service_name) @definition) (rpc (rpc_name) @definition)]
