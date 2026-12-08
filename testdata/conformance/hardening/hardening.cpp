#include "model_benc.hpp"
#include <cassert>
#include <cstddef>
#include <fstream>
#include <map>
#include <string>
#include <variant>
#include <vector>

using namespace models;

static std::vector<std::byte> parse_hex(const std::string& hex) {
  assert(hex.size() % 2 == 0);
  std::vector<std::byte> out;
  out.reserve(hex.size() / 2);
  auto val = [](char c) -> unsigned {
    if (c >= '0' && c <= '9') return static_cast<unsigned>(c - '0');
    if (c >= 'a' && c <= 'f') return static_cast<unsigned>(c - 'a' + 10);
    if (c >= 'A' && c <= 'F') return static_cast<unsigned>(c - 'A' + 10);
    assert(false && "invalid hex char");
    return 0;
  };
  for (std::size_t i = 0; i < hex.size(); i += 2) {
    out.push_back(static_cast<std::byte>((val(hex[i]) << 4) | val(hex[i + 1])));
  }
  return out;
}

static std::map<std::string, std::vector<std::byte>> load_wires() {
  std::ifstream in("wires.txt");
  assert(in.is_open());
  std::map<std::string, std::vector<std::byte>> wires;
  std::string line;
  while (std::getline(in, line)) {
    while (!line.empty() && (line.back() == '\r' || line.back() == ' ')) line.pop_back();
    auto eq = line.find('=');
    if (eq == std::string::npos) continue;
    wires[line.substr(0, eq)] = parse_hex(line.substr(eq + 1));
  }
  return wires;
}

int main() {
  auto wires = load_wires();
  const auto& valid = wires.at("valid");

  {
    Root out{};
    bstd::DecodeDepth d128(128);
    auto r = out.UnmarshalWithDepth(valid, 0, d128);
    assert(std::holds_alternative<std::size_t>(r));
    assert(std::get<std::size_t>(r) == valid.size());
  }

  {
    Root sentinel{};
    sentinel.I = 9999;
    sentinel.S = "keep";
    bstd::DecodeDepth d1(1);
    auto r = sentinel.UnmarshalWithDepth(valid, 0, d1);
    assert(std::holds_alternative<bstd::Error>(r));
    assert(std::get<bstd::Error>(r) == bstd::Error::DecodeLimit);
    assert(sentinel.I == 9999 && sentinel.S == "keep");
  }

  struct Case { const char* name; bstd::Error want; };
  Case bad[] = {
      {"bad_utf8", bstd::Error::InvalidData},
      {"bad_term", bstd::Error::InvalidData},
      {"trunc_end", bstd::Error::BufferTooSmall},
      {"trunc_fixed", bstd::Error::BufferTooSmall},
      {"trunc_numbers", bstd::Error::BufferTooSmall},
      {"dup_key", bstd::Error::InvalidData},
      {"mid_err", bstd::Error::InvalidData},
  };
  for (const auto& tc : bad) {
    Root sentinel{};
    sentinel.I = 9999;
    sentinel.S = "keep";
    const auto& buf = wires.at(tc.name);
    auto r = sentinel.Unmarshal(buf, 0);
    assert(std::holds_alternative<bstd::Error>(r));
    assert(std::get<bstd::Error>(r) == tc.want);
    assert(sentinel.I == 9999 && sentinel.S == "keep");
  }
  return 0;
}
