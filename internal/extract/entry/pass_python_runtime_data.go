package entry

// Code generated from the Python runtime audit (rows PYR-n); the private
// audit test TestPyRuntimeTable keeps it equal to the audit. DO NOT EDIT.

// pyRuntimeData lists, per line, a module, a class, a callbacks value and
// the names the audit classes so: "<module> <class> <callbacks>: <names>".
const pyRuntimeData = `asyncio - none: ALL_COMPLETED FIRST_COMPLETED FIRST_EXCEPTION
asyncio returns none: AbstractEventLoop AbstractEventLoop.close AbstractEventLoop.create_future AbstractEventLoop.default_exception_handler AbstractEventLoop.get_debug AbstractEventLoop.get_exception_handler AbstractEventLoop.get_task_factory AbstractEventLoop.is_closed AbstractEventLoop.is_running AbstractEventLoop.remove_reader AbstractEventLoop.remove_signal_handler AbstractEventLoop.remove_writer AbstractEventLoop.set_debug AbstractEventLoop.set_default_executor AbstractEventLoop.stop AbstractEventLoop.time AbstractServer Barrier BaseEventLoop BaseProtocol BaseTransport BoundedSemaphore BrokenBarrierError BufferedProtocol CancelledError Condition DatagramProtocol DatagramTransport Event EventLoop FrameCallGraphEntry Future FutureCallGraph Handle IncompleteReadError InvalidStateError LifoQueue LimitOverrunError Lock PriorityQueue Protocol Queue QueueEmpty QueueFull QueueShutDown ReadTransport Runner Runner.__enter__ Runner.__exit__ Runner.__init__ Runner.close Runner.get_loop SelectorEventLoop Semaphore SendfileNotAvailableError Server StreamReader StreamReaderProtocol StreamWriter SubprocessProtocol SubprocessTransport Task Task.__init__ Task.cancel Task.cancelled Task.cancelling Task.done Task.exception Task.get_context Task.get_coro Task.get_name Task.get_stack Task.print_stack Task.remove_done_callback Task.result Task.set_exception Task.set_name Task.set_result Task.uncancel TaskGroup TaskGroup.__init__ Timeout TimeoutError TimerHandle Transport WriteTransport _enter_task _leave_task _register_task _unregister_task all_tasks capture_call_graph create_eager_task_factory current_task eager_task_factory format_call_graph future_add_to_awaited_by future_discard_from_awaited_by get_event_loop_policy iscoroutine iscoroutinefunction isfuture new_event_loop print_call_graph set_event_loop set_event_loop_policy timeout timeout_at
asyncio defers later: AbstractEventLoop.add_reader AbstractEventLoop.add_signal_handler AbstractEventLoop.add_writer AbstractEventLoop.call_at AbstractEventLoop.call_later AbstractEventLoop.call_soon AbstractEventLoop.call_soon_threadsafe AbstractEventLoop.connect_accepted_socket AbstractEventLoop.connect_read_pipe AbstractEventLoop.connect_write_pipe AbstractEventLoop.create_connection AbstractEventLoop.create_datagram_endpoint AbstractEventLoop.create_server AbstractEventLoop.create_task AbstractEventLoop.create_unix_connection AbstractEventLoop.create_unix_server AbstractEventLoop.getaddrinfo AbstractEventLoop.getnameinfo AbstractEventLoop.run_in_executor AbstractEventLoop.sendfile AbstractEventLoop.set_exception_handler AbstractEventLoop.set_task_factory AbstractEventLoop.shutdown_asyncgens AbstractEventLoop.shutdown_default_executor AbstractEventLoop.sock_accept AbstractEventLoop.sock_connect AbstractEventLoop.sock_recv AbstractEventLoop.sock_recv_into AbstractEventLoop.sock_recvfrom AbstractEventLoop.sock_recvfrom_into AbstractEventLoop.sock_sendall AbstractEventLoop.sock_sendfile AbstractEventLoop.sock_sendto AbstractEventLoop.start_tls AbstractEventLoop.subprocess_exec AbstractEventLoop.subprocess_shell Task.add_done_callback TaskGroup.__aenter__ TaskGroup.__aexit__ TaskGroup.create_task as_completed create_subprocess_exec create_subprocess_shell create_task ensure_future gather open_connection open_unix_connection run_coroutine_threadsafe shield sleep start_server start_unix_server to_thread wait wait_for wrap_future
asyncio returns sync: AbstractEventLoop.call_exception_handler
asyncio may-block sync: AbstractEventLoop.run_forever AbstractEventLoop.run_until_complete Runner.run run
asyncio may-raise none: get_event_loop get_running_loop
atexit defers later: register
atexit returns none: unregister
builtins returns none: ArithmeticError AssertionError AttributeError BaseException BaseExceptionGroup BlockingIOError BrokenPipeError BufferError BytesWarning ChildProcessError ConnectionAbortedError ConnectionError ConnectionRefusedError ConnectionResetError DeprecationWarning EOFError EncodingWarning EnvironmentError Exception ExceptionGroup FileExistsError FileNotFoundError FloatingPointError FutureWarning GeneratorExit IOError ImportError ImportWarning IndentationError IndexError InterruptedError IsADirectoryError KeyError KeyboardInterrupt LookupError MemoryError ModuleNotFoundError NameError NotADirectoryError NotImplementedError OSError OverflowError PendingDeprecationWarning PermissionError ProcessLookupError PythonFinalizationError RecursionError ReferenceError ResourceWarning RuntimeError RuntimeWarning StopAsyncIteration StopIteration SyntaxError SyntaxWarning SystemError SystemExit TabError TimeoutError TypeError UnboundLocalError UnicodeDecodeError UnicodeEncodeError UnicodeError UnicodeTranslateError UnicodeWarning UserWarning ValueError Warning ZeroDivisionError classmethod compile object staticmethod super
builtins - none: Ellipsis False None NotImplemented True __debug__
builtins unknown sync: __build_class__
builtins reflective none: __import__ delattr eval exec globals locals vars
builtins returns held: abs aiter ascii bin bool bytearray bytes callable chr complex copyright credits dict dir divmod float format frozenset hash hex id int isinstance issubclass iter len license list memoryview next oct ord pow print property range repr reversed round set slice str sum tuple type
builtins returns lazy: all any enumerate filter map zip
builtins defers later: anext
builtins may-block none: breakpoint help input open
builtins exits none: exit quit
builtins reflective held: getattr hasattr setattr
builtins returns sync: max min sorted
contextlib returns none: AbstractAsyncContextManager AbstractContextManager AsyncContextDecorator AsyncExitStack AsyncExitStack.__init__ AsyncExitStack.pop_all ContextDecorator ExitStack ExitStack.__enter__ ExitStack.__init__ ExitStack.pop_all aclosing closing nullcontext redirect_stderr redirect_stdout suppress
contextlib defers later: AsyncExitStack.__aenter__ AsyncExitStack.__aexit__ AsyncExitStack.aclose AsyncExitStack.callback AsyncExitStack.enter_async_context AsyncExitStack.push AsyncExitStack.push_async_callback AsyncExitStack.push_async_exit ExitStack.callback ExitStack.push
contextlib returns sync: AsyncExitStack.enter_context ExitStack.__exit__ ExitStack.close ExitStack.enter_context
contextlib returns held: asynccontextmanager contextmanager
contextlib may-raise none: chdir
functools - none: Placeholder WRAPPER_ASSIGNMENTS WRAPPER_UPDATES
functools returns lazy: cache cached_property lru_cache
functools returns none: cmp_to_key partial partialmethod singledispatch singledispatchmethod total_ordering update_wrapper wraps
functools returns sync: reduce
gc - none: DEBUG_COLLECTABLE DEBUG_LEAK DEBUG_SAVEALL DEBUG_STATS DEBUG_UNCOLLECTABLE callbacks garbage
gc returns held: collect
gc returns none: disable enable freeze get_count get_debug get_freeze_count get_stats get_threshold is_finalized is_tracked isenabled set_debug set_threshold unfreeze
gc reflective none: get_objects get_referents get_referrers
importlib reflective none: __import__ import_module reload
importlib returns none: invalidate_caches
importlib.metadata returns none: DeprecatedNonAbstract Distribution DistributionFinder EntryPoint EntryPoint.__init__ EntryPoint.matches EntryPoints EntryPoints.select FastPath FileHash FreezableDefaultDict Lookup MetadataPathFinder PackageMetadata PackageNotFoundError PackagePath Pair PathDistribution Prepared Sectioned SimplePath always_iterable distributions entry_points method_cache packages_distributions pass_none unique_everseen
importlib.metadata - none: EntryPoint.attr EntryPoint.dist EntryPoint.extras EntryPoint.module EntryPoint.pattern EntryPoints.groups EntryPoints.names
importlib.metadata reflective none: EntryPoint.load
importlib.metadata may-raise none: distribution files metadata requires version
importlib.util reflective lazy: LazyLoader
importlib.util - none: MAGIC_NUMBER
importlib.util returns none: _incompatible_extension_module_restrictions cache_from_source decode_source resolve_name source_from_cache source_hash
importlib.util reflective none: find_spec module_from_spec spec_from_file_location spec_from_loader
inspect - none: AGEN_CLOSED AGEN_CREATED AGEN_RUNNING AGEN_SUSPENDED CORO_CLOSED CORO_CREATED CORO_RUNNING CORO_SUSPENDED CO_ASYNC_GENERATOR CO_COROUTINE CO_GENERATOR CO_HAS_DOCSTRING CO_ITERABLE_COROUTINE CO_METHOD CO_NESTED CO_NEWLOCALS CO_NOFREE CO_OPTIMIZED CO_VARARGS CO_VARKEYWORDS GEN_CLOSED GEN_CREATED GEN_RUNNING GEN_SUSPENDED TPFLAGS_IS_ABSTRACT modulesbyfile
inspect returns none: ArgInfo Arguments Attribute BlockFinder BoundArguments BufferFlags ClassFoundException ClosureVars EndOfBlock FrameInfo FullArgSpec Parameter Signature Traceback classify_class_attrs cleandoc findsource formatannotation formatannotationrelativeto formatargvalues getabsfile getargs getasyncgenstate getattr_static getblock getclasstree getcomments getcoroutinestate getdoc getfile getfullargspec getgeneratorstate getlineno getmembers_static getmodule getmodulename getmro getsource getsourcefile getsourcelines indentsize isabstract isasyncgen isasyncgenfunction isawaitable isbuiltin isclass iscode iscoroutine iscoroutinefunction isdatadescriptor isframe isfunction isgenerator isgeneratorfunction isgetsetdescriptor iskeyword ismemberdescriptor ismethod ismethoddescriptor ismethodwrapper ismodule ispackage isroutine istraceback markcoroutinefunction unwrap walktree
inspect reflective none: currentframe getargvalues getasyncgenlocals getclosurevars getcoroutinelocals getframeinfo getgeneratorlocals getinnerframes getouterframes stack trace
inspect may-raise none: get_annotations getcallargs signature
inspect returns held: getmembers
os - none: CLD_CONTINUED CLD_DUMPED CLD_EXITED CLD_KILLED CLD_STOPPED CLD_TRAPPED CLONE_FILES CLONE_FS CLONE_NEWCGROUP CLONE_NEWIPC CLONE_NEWNET CLONE_NEWNS CLONE_NEWPID CLONE_NEWTIME CLONE_NEWUSER CLONE_NEWUTS CLONE_SIGHAND CLONE_SYSVSEM CLONE_THREAD CLONE_VM EFD_CLOEXEC EFD_NONBLOCK EFD_SEMAPHORE EX_CANTCREAT EX_CONFIG EX_DATAERR EX_IOERR EX_NOHOST EX_NOINPUT EX_NOPERM EX_NOUSER EX_OK EX_OSERR EX_OSFILE EX_PROTOCOL EX_SOFTWARE EX_TEMPFAIL EX_UNAVAILABLE EX_USAGE F_LOCK F_OK F_TEST F_TLOCK F_ULOCK MFD_ALLOW_SEALING MFD_CLOEXEC MFD_HUGETLB MFD_HUGE_16GB MFD_HUGE_16MB MFD_HUGE_1GB MFD_HUGE_1MB MFD_HUGE_256MB MFD_HUGE_2GB MFD_HUGE_2MB MFD_HUGE_32MB MFD_HUGE_512KB MFD_HUGE_512MB MFD_HUGE_64KB MFD_HUGE_8MB MFD_HUGE_MASK MFD_HUGE_SHIFT NGROUPS_MAX O_ACCMODE O_APPEND O_ASYNC O_CLOEXEC O_CREAT O_DIRECT O_DIRECTORY O_DSYNC O_EXCL O_FSYNC O_LARGEFILE O_NDELAY O_NOATIME O_NOCTTY O_NOFOLLOW O_NONBLOCK O_PATH O_RDONLY O_RDWR O_RSYNC O_SYNC O_TMPFILE O_TRUNC O_WRONLY POSIX_FADV_DONTNEED POSIX_FADV_NOREUSE POSIX_FADV_NORMAL POSIX_FADV_RANDOM POSIX_FADV_SEQUENTIAL POSIX_FADV_WILLNEED POSIX_SPAWN_CLOSE POSIX_SPAWN_DUP2 POSIX_SPAWN_OPEN PRIO_PGRP PRIO_PROCESS PRIO_USER P_ALL P_NOWAIT P_NOWAITO P_PGID P_PID P_PIDFD P_WAIT RTLD_DEEPBIND RTLD_GLOBAL RTLD_LAZY RTLD_LOCAL RTLD_NODELETE RTLD_NOLOAD RTLD_NOW R_OK SCHED_BATCH SCHED_DEADLINE SCHED_FIFO SCHED_IDLE SCHED_NORMAL SCHED_OTHER SCHED_RESET_ON_FORK SCHED_RR SEEK_CUR SEEK_DATA SEEK_END SEEK_HOLE SEEK_SET SPLICE_F_MORE SPLICE_F_MOVE SPLICE_F_NONBLOCK ST_APPEND ST_MANDLOCK ST_NOATIME ST_NODEV ST_NODIRATIME ST_NOEXEC ST_NOSUID ST_RDONLY ST_RELATIME ST_SYNCHRONOUS ST_WRITE TFD_CLOEXEC TFD_NONBLOCK TFD_TIMER_ABSTIME TMP_MAX WCONTINUED WEXITED WNOHANG WNOWAIT WSTOPPED WUNTRACED W_OK XATTR_CREATE XATTR_REPLACE XATTR_SIZE_MAX X_OK altsep confstr_names curdir defpath devnull environ environb extsep linesep name pardir pathconf_names pathsep sep supports_bytes_environ supports_dir_fd supports_effective_ids supports_fd supports_follow_symlinks sysconf_names
os returns none: DirEntry PathLike WCOREDUMP WEXITSTATUS WIFCONTINUED WIFEXITED WIFSIGNALED WIFSTOPPED WSTOPSIG WTERMSIG cpu_count error fsdecode fsencode get_blocking get_exec_path get_inheritable get_terminal_size getcwd getcwdb getegid getenv getenvb geteuid getgid getgrouplist getgroups getlogin getpgid getpgrp getpid getppid getpriority getresgid getresuid getsid getuid getxattr isatty major makedev minor process_cpu_count putenv reload_environ sched_get_priority_max sched_get_priority_min sched_getaffinity sched_getparam sched_getscheduler sched_param sched_yield stat_result statvfs_result strerror sync terminal_size times times_result umask uname uname_result unsetenv urandom waitid_result waitstatus_to_exitcode
os exits none: _exit abort execl execle execlp execlpe execv execve execvp execvpe kill killpg
os may-raise none: access chdir chmod chown chroot close closerange confstr ctermid device_encoding dup dup2 eventfd eventfd_write fchdir fchmod fchown fdatasync fdopen fpathconf fstat fstatvfs fsync ftruncate getloadavg grantpt initgroups lchown link listdir listxattr lockf login_tty lseek lstat makedirs memfd_create mkdir mkfifo mknod nice openpty pathconf pidfd_open pipe pipe2 posix_fadvise posix_fallocate posix_openpt ptsname readlink remove removedirs removexattr rename renames replace rmdir scandir sched_rr_get_interval sched_setaffinity sched_setparam sched_setscheduler set_blocking set_inheritable setegid seteuid setgid setgroups setns setpgid setpgrp setpriority setregid setresgid setresuid setreuid setsid setuid setxattr stat statvfs symlink sysconf tcgetpgrp tcsetpgrp timerfd_create timerfd_gettime timerfd_gettime_ns timerfd_settime timerfd_settime_ns truncate ttyname unlink unlockpt unshare utime
os may-block none: eventfd_read open popen posix_spawn posix_spawnp pread preadv pwrite pwritev read readinto readv sendfile spawnl spawnle spawnlp spawnlpe spawnv spawnve spawnvp spawnvpe splice system wait wait3 wait4 waitid waitpid write writev
os unknown none: fork forkpty
os returns held: fspath
os returns lazy: fwalk walk
os defers later: register_at_fork
pkgutil returns none: ModuleInfo get_importer iter_importer_modules iter_zipimport_modules
pkgutil reflective none: extend_path resolve_name
pkgutil may-raise none: get_data read_code
pkgutil returns lazy: iter_importers iter_modules
pkgutil reflective lazy: walk_packages
runpy reflective none: run_module run_path
signal returns none: Handlers ItimerError Sigmasks Signals getitimer getsignal pidfd_send_signal pthread_sigmask set_wakeup_fd siginterrupt sigpending strsignal struct_siginfo valid_signals
signal - none: ITIMER_PROF ITIMER_REAL ITIMER_VIRTUAL NSIG SIGABRT SIGALRM SIGBUS SIGCHLD SIGCLD SIGCONT SIGFPE SIGHUP SIGILL SIGINT SIGIO SIGIOT SIGKILL SIGPIPE SIGPOLL SIGPROF SIGPWR SIGQUIT SIGRTMAX SIGRTMIN SIGSEGV SIGSTKFLT SIGSTOP SIGSYS SIGTERM SIGTRAP SIGTSTP SIGTTIN SIGTTOU SIGURG SIGUSR1 SIGUSR2 SIGVTALRM SIGWINCH SIGXCPU SIGXFSZ SIG_BLOCK SIG_DFL SIG_IGN SIG_SETMASK SIG_UNBLOCK
signal defers later: alarm setitimer signal
signal exits none: default_int_handler pthread_kill raise_signal
signal may-block none: pause sigtimedwait sigwait sigwaitinfo
subprocess returns none: CalledProcessError CompletedProcess Popen.__enter__ Popen.kill Popen.poll Popen.send_signal Popen.terminate SubprocessError TimeoutExpired list2cmdline
subprocess - none: DEVNULL PIPE Popen.universal_newlines STDOUT
subprocess defers later: Popen Popen.__init__
subprocess may-block none: Popen.__exit__ Popen.communicate Popen.wait call check_call check_output getoutput getstatusoutput run
sys may-block none: __breakpointhook__ breakpointhook
sys returns none: __displayhook__ __excepthook__ __unraisablehook__ _clear_internal_caches _clear_type_cache _debugmallocstats _is_gil_enabled _is_immortal _is_interned activate_stack_trampoline deactivate_stack_trampoline displayhook exc_info excepthook exception get_asyncgen_hooks get_coroutine_origin_tracking_depth get_int_max_str_digits getallocatedblocks getdefaultencoding getdlopenflags getfilesystemencodeerrors getfilesystemencoding getprofile getrecursionlimit getrefcount getsizeof getswitchinterval gettrace getunicodeinternedsize intern is_finalizing is_remote_debug_enabled is_stack_trampoline_active remote_exec set_coroutine_origin_tracking_depth set_int_max_str_digits setdlopenflags setrecursionlimit setswitchinterval unraisablehook
sys - none: __stderr__ __stdin__ __stdout__ _jit _xoptions abiflags api_version argv base_exec_prefix base_prefix builtin_module_names byteorder copyright dont_write_bytecode exec_prefix executable flags float_info float_repr_style hash_info hexversion implementation int_info maxsize maxunicode meta_path modules monitoring orig_argv path path_hooks path_importer_cache platform platlibdir prefix pycache_prefix stderr stdin stdlib_module_names stdout thread_info version version_info warnoptions
sys reflective none: _current_exceptions _current_frames _getframe _getframemodulename
sys reflective later: addaudithook setprofile settrace
sys returns held: audit
sys reflective sync: call_tracing
sys exits none: exit
sys returns later: set_asyncgen_hooks
threading returns none: Barrier BoundedSemaphore BrokenBarrierError Condition Event Lock RLock Semaphore Thread Thread.__init__ Thread.getName Thread.isDaemon Thread.is_alive Thread.setDaemon Thread.setName Timer Timer.__init__ Timer.cancel __excepthook__ activeCount active_count currentThread current_thread enumerate excepthook get_ident get_native_id getprofile gettrace local main_thread stack_size
threading - none: TIMEOUT_MAX Thread.daemon Thread.ident Thread.name Thread.native_id
threading may-block none: Thread.join
threading returns sync: Thread.run
threading defers later: Thread.start
threading may-block sync: Timer.run
threading reflective later: setprofile setprofile_all_threads settrace settrace_all_threads
typing - none: AbstractSet Annotated AnyStr AsyncGenerator AsyncIterable AsyncIterator Awaitable ByteString CT_co Callable ChainMap ClassVar Collection Concatenate Container Coroutine Counter DefaultDict Deque Dict EXCLUDED_ATTRIBUTES Final FrozenSet Generator Hashable ItemsView Iterable Iterator KT KeysView List Literal LiteralString Mapping MappingView Match MutableMapping MutableSequence MutableSet Never NoDefault NoReturn NotRequired Optional OrderedDict ReadOnly Required Reversible Self Sequence Set Sized T TYPE_CHECKING T_co T_contra Tuple Type TypeAlias TypeGuard TypeIs Unpack VT VT_co V_co ValuesView
typing returns none: Any BinaryIO Generic IO NamedTupleMeta NewType ParamSpec ParamSpecArgs ParamSpecKwargs Protocol SupportsAbs SupportsBytes SupportsComplex SupportsFloat SupportsIndex SupportsInt SupportsRound Text TextIO TypeAliasType TypeVar TypeVarTuple Union assert_type cast clear_overloads dataclass_transform final get_args get_origin get_overloads get_protocol_members is_protocol is_typeddict no_type_check no_type_check_decorator overload override reveal_type runtime_checkable
typing returns held: NamedTuple TypedDict
typing may-raise none: assert_never evaluate_forward_ref get_type_hints`
