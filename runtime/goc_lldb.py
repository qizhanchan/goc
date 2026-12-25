"""lldb formatters for goc programs.

Shows the runtime's types as a goc programmer writes them: a `string` as
its text, `Vec[T]` and `[N]T` as their elements, `map[K]V` as its entries,
`?T` as `nil` or the value, and an enum as its variant and payload.

`goc debug` loads this; by hand, in lldb:

    command script import <goc root>/runtime/goc_lldb.py
"""

import lldb


def _find(value, name, depth=12):
    """The member `name` of `value`, searched breadth first through its
    members (libc++ keeps its fields a few levels down)."""
    level = [value]
    for _ in range(depth):
        next_level = []
        for v in level:
            if not v.IsValid():
                continue
            child = v.GetChildMemberWithName(name)
            if child.IsValid():
                return child
            for i in range(v.GetNumChildren()):
                next_level.append(v.GetChildAtIndex(i))
        level = next_level
    return None


def _uint(value):
    return value.GetValueAsUnsigned() if value is not None else 0


def _read_string(process, address, length):
    if length <= 0 or address == 0:
        return ""
    error = lldb.SBError()
    data = process.ReadMemory(address, min(length, 1 << 16), error)
    if not error.Success():
        return None
    return data.decode("utf-8", errors="replace")


def _quote(text):
    return '"' + text.replace("\\", "\\\\").replace('"', '\\"').replace(
        "\n", "\\n") + '"'


# ---------------------------------------------------------------- string


def string_summary(valobj, _dict):
    value = valobj.GetNonSyntheticValue()
    data = _uint(_find(value, "data_"))
    length = _uint(_find(value, "len_"))
    text = _read_string(valobj.GetProcess(), data, length)
    return "<unreadable>" if text is None else _quote(text)


# ------------------------------------------------- Vec[T], [N]T, slices


class _ElementsProvider:
    """Children `[0]`, `[1]`, ... of type T from a start address and a
    count, which subclasses find."""

    def __init__(self, valobj, _dict):
        self.valobj = valobj
        self.start = 0
        self.count = 0
        self.elem_type = None

    def find(self):
        raise NotImplementedError

    def update(self):
        value = self.valobj.GetNonSyntheticValue()
        self.elem_type = value.GetType().GetTemplateArgumentType(0)
        self.start, self.count = self.find(value)
        self.count = max(0, min(self.count, 10000))
        return False

    def num_children(self):
        return self.count

    def get_child_index(self, name):
        try:
            return int(name.lstrip("[").rstrip("]"))
        except ValueError:
            return -1

    def get_child_at_index(self, index):
        if index < 0 or index >= self.count or not self.elem_type:
            return None
        size = self.elem_type.GetByteSize()
        return self.valobj.CreateValueFromAddress(
            "[%d]" % index, self.start + index * size, self.elem_type)

    def has_children(self):
        return True


class VecProvider(_ElementsProvider):
    def find(self, value):
        begin = _find(value, "__begin_")
        start = _uint(begin)
        size = _find(value, "__size_")
        if size is not None:
            return start, _uint(size)
        end = _uint(_find(value, "__end_"))
        elem_size = self.elem_type.GetByteSize() or 1
        return start, (end - start) // elem_size


class ArrayProvider:
    """`[N]T`: the elements of its C array member, which the debugger can
    read even where the array isn't in memory."""

    def __init__(self, valobj, _dict):
        self.valobj = valobj
        self.storage = None

    def update(self):
        self.storage = _find(self.valobj.GetNonSyntheticValue(), "v_")
        return False

    def num_children(self):
        return self.storage.GetNumChildren() if self.storage else 0

    def get_child_index(self, name):
        try:
            return int(name.lstrip("[").rstrip("]"))
        except ValueError:
            return -1

    def get_child_at_index(self, index):
        if not self.storage or index < 0 or index >= self.num_children():
            return None
        return self.storage.GetChildAtIndex(index)

    def has_children(self):
        return True


class SliceProvider(_ElementsProvider):
    def find(self, value):
        return _uint(_find(value, "p_")), _uint(_find(value, "n_"))


def elements_summary(valobj, _dict):
    return "len=%d" % valobj.GetNumChildren()


# ---------------------------------------------------------------- ?T


def optional_summary(valobj, _dict):
    value = valobj.GetNonSyntheticValue()
    engaged = _find(value, "__engaged_")
    if engaged is None:
        return None
    if not engaged.GetValueAsUnsigned():
        return "nil"
    inner = _find(value, "__val_")
    if inner is None:
        return "<set>"
    summary = inner.GetSummary()
    return summary if summary else inner.GetValue()


# ------------------------------------------------------------ map[K]V


class MapProvider:
    """Entries `[key]` of a `map[K]V`, walking libc++'s node list."""

    def __init__(self, valobj, _dict):
        self.valobj = valobj
        self.entries = []

    def update(self):
        self.entries = []
        value = self.valobj.GetNonSyntheticValue()
        key_type = value.GetType().GetTemplateArgumentType(0)
        val_type = value.GetType().GetTemplateArgumentType(1)
        process = self.valobj.GetProcess()
        pointer = self.valobj.GetTarget().GetAddressByteSize()
        error = lldb.SBError()
        # Self-hosted C-ABI runtime (0.5+): GocMap* open-addressing table.
        goc_map = _find(value, "goc_map_")
        if goc_map is not None:
            mptr = _uint(goc_map)
            if mptr != 0:
                # struct GocMap (runtime/cabi/rt_core.cpp): len, used, cap,
                # val_offset, slot_stride, tags, slots.
                cap = process.ReadUnsignedFromMemory(mptr + 16, 8, error)
                val_off = process.ReadUnsignedFromMemory(mptr + 24, 8, error)
                stride = process.ReadUnsignedFromMemory(mptr + 32, 8, error)
                tags_ptr = process.ReadPointerFromMemory(mptr + 40, error)
                slots_ptr = process.ReadPointerFromMemory(mptr + 48, error)
                if error.Success() and tags_ptr and slots_ptr and cap <= 100000:
                    tags = process.ReadMemory(tags_ptr, cap * 4, error)
                    if error.Success():
                        # A tag's high bit: the slot is in use.
                        for idx in range(cap):
                            if tags[idx * 4 + 3] >= 0x80 and len(self.entries) < 10000:
                                slot = slots_ptr + idx * stride
                                self.entries.append((slot, slot + val_off))
            self.key_type = key_type
            self.val_type = val_type
            return False
        first = _find(value, "__first_node_")
        node = _uint(_find(first, "__next_")) if first is not None else 0
        # A node: next pointer, hash, then the (key, value) pair.
        align = max(key_type.GetByteSize() and _align(key_type) or 1,
                    val_type.GetByteSize() and _align(val_type) or 1)
        key_offset = _round_up(2 * pointer, align)
        val_offset = key_offset + _round_up(key_type.GetByteSize(),
                                            _align(val_type))
        while node != 0 and len(self.entries) < 10000:
            self.entries.append((node + key_offset, node + val_offset))
            node = process.ReadPointerFromMemory(node, error)
            if not error.Success():
                break
        self.key_type = key_type
        self.val_type = val_type
        return False

    def num_children(self):
        return len(self.entries)

    def get_child_index(self, _name):
        return -1

    def get_child_at_index(self, index):
        if index < 0 or index >= len(self.entries):
            return None
        key_address, val_address = self.entries[index]
        key = self.valobj.CreateValueFromAddress("key", key_address,
                                                 self.key_type)
        name = key.GetSummary() or key.GetValue() or str(index)
        return self.valobj.CreateValueFromAddress("[%s]" % name, val_address,
                                                  self.val_type)

    def has_children(self):
        return True


def _align(sbtype):
    # lldb has no alignment query; scalars and pointers are naturally
    # aligned, and the runtime's classes hold pointers or 8-byte integers.
    size = sbtype.GetByteSize()
    return size if size in (1, 2, 4, 8) else 8


def _round_up(n, align):
    return (n + align - 1) // align * align


def map_summary(valobj, _dict):
    return "len=%d" % valobj.GetNumChildren()


# --------------------------------------------------------------- enums


def is_enum(sbtype, _dict):
    """A goc enum: a class whose storage member is `goc_e`."""
    t = sbtype.GetCanonicalType()
    if t.GetTypeClass() not in (lldb.eTypeClassClass, lldb.eTypeClassStruct):
        return False
    for i in range(t.GetNumberOfFields()):
        if t.GetFieldAtIndex(i).GetName() == "goc_e":
            return True
    return False


def _variant_names(target, type_name):
    """The variant names of enum `type_name`, from the table the compiler
    emits beside it (`goc_enum_names_<package>_<Enum>`)."""
    parts = type_name.split("::")
    name = parts[-1]
    package = "main"
    if len(parts) >= 2 and parts[-2] != "main":
        # `<name>_<hash>` for goc package `<name>` (codegen_debug.goc,
        # debugPkgName), which the compiler names the table after.
        package = parts[-2]
    for symbol_name in ("goc_enum_names_%s_%s" % (package, name),
                        "_goc_enum_names_%s_%s" % (package, name)):
        symbols = target.FindSymbols(symbol_name)
        for i in range(symbols.GetSize()):
            symbol = symbols.GetContextAtIndex(i).GetSymbol()
            address = symbol.GetStartAddress().GetLoadAddress(target)
            if address == lldb.LLDB_INVALID_ADDRESS:
                continue
            error = lldb.SBError()
            size = symbol.GetEndAddress().GetLoadAddress(target) - address
            data = target.GetProcess().ReadMemory(address, max(size, 1),
                                                  error)
            if error.Success():
                # The table ends at a double NUL; the symbol's extent can
                # run on into whatever the linker placed after it.
                end = data.find(b"\0\0")
                if end >= 0:
                    data = data[:end]
                return data.rstrip(b"\0").decode("utf-8", "replace").split("\0")
    return []


def enum_summary(valobj, _dict):
    value = valobj.GetNonSyntheticValue()
    storage = value.GetChildMemberWithName("goc_e")
    tag = _find(storage, "tag_")
    buf = _find(storage, "buf_")
    if tag is None or buf is None:
        return None
    index = tag.GetValueAsSigned()
    names = _variant_names(valobj.GetTarget(), value.GetType().GetName())
    variant = names[index] if 0 <= index < len(names) else "variant %d" % index
    payload_type = storage.GetType().GetCanonicalType() \
        .GetTemplateArgumentType(index)
    if not payload_type or not payload_type.IsValid() or \
            payload_type.GetName().endswith("enum_unit"):
        return variant
    payload = valobj.CreateValueFromAddress("payload", buf.GetLoadAddress(),
                                            payload_type)
    shown = payload.GetSummary() or payload.GetValue()
    if shown is None:
        fields = []
        for i in range(payload.GetNumChildren()):
            c = payload.GetChildAtIndex(i)
            fields.append("%s: %s" % (c.GetName(), c.GetSummary() or
                                      c.GetValue()))
        shown = "{" + ", ".join(fields) + "}"
    return "%s(%s)" % (variant, shown)


# ------------------------------------------------------------- loading


def __lldb_init_module(debugger, _dict):
    module = __name__
    commands = [
        "type summary add -w goc -F %s.string_summary -x '^goc::string$'",
        "type synthetic add -w goc -l %s.VecProvider -x '^goc::Vec<.+>$'",
        "type summary add -w goc -F %s.elements_summary -e -x "
        "'^goc::Vec<.+>$'",
        "type synthetic add -w goc -l %s.ArrayProvider -x "
        "'^goc::FixedArray<.+>$'",
        "type summary add -w goc -F %s.elements_summary -e -x "
        "'^goc::FixedArray<.+>$'",
        "type synthetic add -w goc -l %s.SliceProvider -x "
        "'^goc::(Slice|View)<.+>$'",
        "type summary add -w goc -F %s.elements_summary -e -x "
        "'^goc::(Slice|View)<.+>$'",
        "type summary add -w goc -F %s.optional_summary -x "
        "'^goc::Optional<.+>$'",
        "type synthetic add -w goc -l %s.MapProvider -x '^goc::Map<.+>$'",
        "type summary add -w goc -F %s.map_summary -e -x "
        "'^goc::Map<.+>$'",
        "type summary add -w goc -F %s.enum_summary "
        "--recognizer-function %s.is_enum",
    ]
    for command in commands:
        debugger.HandleCommand(command.replace("%s", module))
    debugger.HandleCommand("type category enable goc")
