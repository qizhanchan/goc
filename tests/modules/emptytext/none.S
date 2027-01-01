// Nothing for any processor goc runs on.
#if defined(__vax__)
.text
	ret
#endif
#if defined(__ELF__)
.section .note.GNU-stack,"",%progbits
#endif
