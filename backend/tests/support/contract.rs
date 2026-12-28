//! Reads `port/contract/` and compares a value with what it describes.

use std::collections::BTreeMap;
use std::path::Path;
use std::{env, fs};

use serde_json::Value;

pub type Contract = BTreeMap<String, Value>;

pub fn contract() -> Contract {
    fs::read_dir(Path::new(env!("CARGO_MANIFEST_DIR")).join("port/contract"))
        .unwrap()
        .map(|entry| entry.unwrap())
        .map(|entry| {
            let name = entry.file_name().into_string().unwrap();
            let file = serde_json::from_str(&fs::read_to_string(entry.path()).unwrap());

            (name.clone(), file.unwrap_or_else(|error| panic!("{name}: {error}")))
        })
        .collect()
}

/// Follows a `$ref` to another place in the same file or in `shared.json`.
pub fn follow<'a>(contract: &'a Contract, file: &'a str, reference: &str) -> Option<(&'a str, &'a Value)> {
    let (target, pointer) = reference.split_once('#')?;
    let (name, document) = contract.get_key_value(if target.is_empty() { file } else { target })?;

    Some((name, document.pointer(pointer)?))
}

/// Why `value` doesn't fit `schema`, for the few keywords the contract uses.
pub fn mismatch(contract: &Contract, file: &str, schema: &Value, value: &Value) -> Option<String> {
    if let Some(reference) = schema["$ref"].as_str() {
        let (file, schema) = follow(contract, file, reference)?;
        return mismatch(contract, file, schema, value);
    }
    if let Some(options) = schema["anyOf"].as_array() {
        let problems: Option<Vec<String>> = options
            .iter()
            .map(|option| mismatch(contract, file, option, value))
            .collect();
        return problems.map(|problems| problems.join(" or "));
    }
    if schema["enum"]
        .as_array()
        .is_some_and(|allowed| !allowed.contains(value))
    {
        return Some(format!("{value} isn't one of {}", schema["enum"]));
    }

    let kind = match value {
        Value::Null => "null",
        Value::Bool(_) => "boolean",
        Value::Number(number) if number.is_f64() => "number",
        Value::Number(_) => "integer",
        Value::String(_) => "string",
        Value::Array(_) => "array",
        Value::Object(_) => "object",
    };
    let types: Vec<&str> = match &schema["type"] {
        Value::String(one) => vec![one],
        Value::Array(many) => many.iter().filter_map(Value::as_str).collect(),
        _ => return None,
    };
    let fits = types.contains(&kind) || (kind == "integer" && types.contains(&"number"));
    if !fits {
        return Some(format!("{value} is {kind}, not {types:?}"));
    }

    match value {
        Value::Array(items) => items
            .iter()
            .find_map(|item| mismatch(contract, file, &schema["items"], item)),
        Value::Object(fields) => object_mismatch(contract, file, schema, fields),
        _ => None,
    }
}

fn object_mismatch(
    contract: &Contract,
    file: &str,
    schema: &Value,
    fields: &serde_json::Map<String, Value>,
) -> Option<String> {
    let known = schema["properties"].as_object()?;
    let required = schema["required"].as_array().into_iter().flatten();

    required
        .filter_map(Value::as_str)
        .find(|name| !fields.contains_key(*name))
        .map(|name| format!("{name} is missing"))
        .or_else(|| {
            fields.iter().find_map(|(name, value)| match known.get(name) {
                Some(schema) => mismatch(contract, file, schema, value).map(|problem| format!("{name}: {problem}")),
                None => Some(format!("{name} isn't in the contract")),
            })
        })
}
