/* The Cortex-M part of a bare-metal goc program's linker script, as Rust's
   cortex-m-rt link.x: the program's own script gives MEMORY (a FLASH and a
   RAM region) and then `INCLUDE cortex_m.ld`. The symbols are the ones the
   start-up code in goc_core.h uses. */

ENTRY(Reset_Handler)
_stack_top = ORIGIN(RAM) + LENGTH(RAM);

/* The exception handlers a program doesn't define stop it. */
PROVIDE(NMI_Handler = goc_default_handler);
PROVIDE(HardFault_Handler = goc_default_handler);
PROVIDE(MemManage_Handler = goc_default_handler);
PROVIDE(BusFault_Handler = goc_default_handler);
PROVIDE(UsageFault_Handler = goc_default_handler);
PROVIDE(SVCall_Handler = goc_default_handler);
PROVIDE(DebugMonitor_Handler = goc_default_handler);
PROVIDE(PendSV_Handler = goc_default_handler);
PROVIDE(SysTick_Handler = goc_default_handler);

SECTIONS
{
  .isr_vector : { KEEP(*(.isr_vector)) } > FLASH
  .text : { *(.text .text.*) } > FLASH
  .rodata : { *(.rodata .rodata.*) } > FLASH
  .ARM.exidx : { *(.ARM.exidx .ARM.exidx.*) } > FLASH
  .init_array : ALIGN(4) {
    __init_array_start = .;
    KEEP(*(SORT(.init_array.*)))
    KEEP(*(.init_array))
    __init_array_end = .;
  } > FLASH

  . = ALIGN(4);
  _sidata = LOADADDR(.data);
  .data : ALIGN(4) {
    . = ALIGN(4);
    _sdata = .;
    *(.data .data.*)
    . = ALIGN(4);
    _edata = .;
  } > RAM AT > FLASH
  .bss (NOLOAD) : ALIGN(4) {
    . = ALIGN(4);
    _sbss = .;
    *(.bss .bss.* COMMON)
    . = ALIGN(4);
    _ebss = .;
  } > RAM
}
