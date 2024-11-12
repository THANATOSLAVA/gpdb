#include <unistd.h>
#include <stdarg.h>
#include <stddef.h>
#include <setjmp.h>
#include "cmockery.h"

/*
 * Use 5 second to ensure that we are polling when testing and not hit weird
 * race conditions
 */
#define RX_THREAD_POLL_TIMEOUT (5000)
#include "../../motion/ic_udpifc.c"

bool break_loop = false;

/*
 * PROTOTYPES
 */

extern ssize_t __real_sendto(int sockfd, const void *buf, size_t len, int flags,
							 const struct sockaddr *dest_addr, socklen_t addrlen);
int __wrap_errcode(int sqlerrcode);
int __wrap_errdetail(const char *fmt,...);
int __wrap_errmsg(const char *fmt,...);
ssize_t __wrap_sendto(int sockfd, const void *buf, size_t len, int flags,
					  const struct sockaddr *dest_addr, socklen_t addrlen);
void __wrap_elog_finish(int elevel, const char *fmt,...);
void __wrap_elog_start(const char *filename, int lineno, const char *funcname);
void __wrap_errfinish(int dummy __attribute__((unused)),...);
void __wrap_errstart(int elevel, const char *filename, int lineno, const char *funcname, const char *domain);
void __wrap_write_log(const char *fmt,...);

/*
 * WRAPPERS
 */

int __wrap_errcode(int sqlerrcode)  {return 0;}
int __wrap_errdetail(const char *fmt,...) { return 0; }
int __wrap_errmsg(const char *fmt,...) { return 0; }
void __wrap_elog_start(const char *filename, int lineno, const char *funcname) {}
void __wrap_errfinish(int dummy __attribute__((unused)),...) {}
void __wrap_errstart(int elevel, const char *filename, int lineno, const char *funcname, const char *domain){}

void __wrap_write_log(const char *fmt,...)
{
	printf("%s\n", fmt);
}

void __wrap_elog_finish(int elevel, const char *fmt,...)
{
	assert_true(elevel <= LOG);
}

ssize_t __wrap_sendto(int sockfd, const void *buf, size_t len, int flags, const struct sockaddr *dest_addr, socklen_t addrlen)
{
	assert_true(sockfd != PGINVALID_SOCKET);
	return	__real_sendto(sockfd, buf, len, flags, dest_addr, addrlen);
}

/*
 * HELPER FUNCTIONS
 */

static void
start_receiver()
{
	pthread_attr_t	t_atts;
	sigset_t		pthread_sigs;
	int				pthread_err;

	pthread_attr_init(&t_atts);
	pthread_attr_setstacksize(&t_atts, Max(PTHREAD_STACK_MIN, (128 * 1024)));
	ic_set_pthread_sigmasks(&pthread_sigs);
	pthread_err = pthread_create(&ic_control_info.threadHandle, &t_atts, rxThreadFunc, NULL);
	ic_reset_pthread_sigmasks(&pthread_sigs);

	pthread_attr_destroy(&t_atts);
	if (pthread_err != 0)
	{
		ic_control_info.threadCreated = false;
		printf("failed to create thread");
		fail();
	}

	ic_control_info.threadCreated = true;
}

/*
 * START UNIT TEST
 */

/* unittest to ensure that self-pipe interacts as expected for multiple platforms */
static void
test_run_self_pipe(void **state)
{
	initMutex(&ic_control_info.lock);

	/* setup listening socket to get through an assert */
	uint16 listenerPort;
	int txFamily;
	interconnect_address = "0.0.0.0";
	setupUDPListeningSocket(&UDP_listenerFd, &listenerPort, &txFamily);

	/*
	 * The receiver thread is waiting for the data on the read pipe.
	 * The main thread will send a byte to the write pipe.
	 * We expect poll to detect that the read pipe file descriptor has data in the rxThreadFunc.
	 */
	struct timeval start, end;
	long start_ms, end_ms;

	setupUDPReceiverSelfPipe();

	gettimeofday(&start, NULL);
	start_receiver();
	proc_exit_inprogress = true;
	sleep(1);
	WaitInterconnectQuitUDPIFC();
	gettimeofday(&end, NULL);

	start_ms = start.tv_sec * 1000 + start.tv_usec / 1000;
	end_ms =  end.tv_sec * 1000 + end.tv_usec / 1000;
	/*
	 * Wait for the pipe short-circuit; this is a very generous amount, since
	 * this should take at most 1 to 2 ms.
	 */
	if (end_ms - start_ms > RX_THREAD_POLL_TIMEOUT)
	{
		printf("expect to receive the signal immediately, but took %lu ms\n", end_ms - start_ms);
		fail();
	}
}

int
main(int argc, char* argv[])
{
	cmockery_parse_arguments(argc, argv);

	log_min_messages = DEBUG1;
	gp_log_interconnect = GPVARS_VERBOSITY_DEBUG;

	const UnitTest tests[] = {
		unit_test(test_run_self_pipe),
	};
	return run_tests(tests);
}
