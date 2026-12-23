// Command load measures how fast the apps get their toggles. It starts this
// service and user-group-service, plays Keycloak for both, so that thousands of
// users can be signed in, and sends requests at a constant rate. Run it with
// load_test.sh.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	togglesAddress = "127.0.0.1:18082"
	groupsAddress  = "127.0.0.1:18081"

	users      = 5000
	groups     = 5
	groupSize  = 100_000
	toggles    = 100
	groupEvery = 5 // toggles: the first of so many has a rule with a group

	limit      = 100 * time.Millisecond // for 95% of the requests
	groupsLast = 10 * time.Second       // how long the service uses groups without asking again
)

func main() {
	var o options
	flag.StringVar(&o.toggles, "toggles", "", "program of this service")
	flag.StringVar(&o.togglesDatabase, "toggles-database", "", "address of an empty database for it")
	flag.StringVar(&o.groups, "groups", "", "program of user-group-service")
	flag.StringVar(&o.groupsDatabase, "groups-database", "", "address of an empty database for it")
	flag.IntVar(&o.rate, "rate", 2000, "requests per second")
	flag.IntVar(&o.seconds, "seconds", 15, "length of each measurement")
	flag.Parse()
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "load test:", err)
		os.Exit(1)
	}
}

type options struct {
	toggles, togglesDatabase, groups, groupsDatabase string
	rate, seconds                                    int
}

func run(o options) error {
	id, err := startIdentity()
	if err != nil {
		return err
	}
	groupService, stop, err := start(o.groups, groupsAddress, o.groupsDatabase, "OIDC_ISSUER="+id.issuer("staff"))
	if err != nil {
		return err
	}
	defer stop()
	toggleService, stop, err := start(o.toggles, togglesAddress, o.togglesDatabase, "OIDC_ISSUER="+id.issuer("staff"),
		"APP_OIDC_ISSUER="+id.issuer("app"), "OIDC_CLIENT_SECRET=secret", "USER_GROUP_SERVICE_URL=http://"+groupsAddress)
	if err != nil {
		return err
	}
	defer stop()
	if err := fill(id.token("staff", "admin", "editor")); err != nil {
		return err
	}
	tokens := make([]string, users)
	for i := range tokens {
		tokens[i] = id.token("app", userID(i), "")
	}
	fmt.Printf("%d signed-in users, %d toggles, %d of them with a group, %d groups of %d members\n",
		users, toggles, toggles/groupEvery, groups, groupSize)

	failures := []error{measure("both services work", o, tokens)}

	// A service that hangs is worse than one that is down: nothing says so.
	if err := groupService.Signal(syscall.SIGSTOP); err != nil {
		return err
	}
	time.Sleep(groupsLast)
	failures = append(failures, measure("user-group-service hangs", o, tokens))
	if err := groupService.Signal(syscall.SIGCONT); err != nil {
		return err
	}

	memory, err := exec.Command("ps", "-o", "rss=", "-p", fmt.Sprint(toggleService.Pid)).Output()
	if err != nil {
		return err
	}
	fmt.Printf("memory of this service: %s KB\n", strings.TrimSpace(string(memory)))
	return errors.Join(failures...)
}

// start starts a service and waits until it is ready.
func start(program, address, database string, settings ...string) (process *os.Process, stop func(), err error) {
	command := exec.Command(program)
	command.Env = append(settings, "ENVIRONMENT=development", "AUTH_MODE=keycloak", "HTTP_ADDR="+address, "PUBLIC_URL=http://"+address, "DATABASE_URL="+database)
	if err := command.Start(); err != nil {
		return nil, nil, err
	}
	stop = func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	}
	for range 100 {
		if response, err := http.Get("http://" + address + "/readyz"); err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusNoContent {
				return command.Process, stop, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	return nil, nil, fmt.Errorf("%s isn't ready after 10 seconds", program)
}

func userID(number int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", number) }

// isTester reports whether a user is in the first group. Every second one is.
func isTester(user int) bool { return user%2 == 0 }

// fill creates the groups with their members and the toggles.
func fill(token string) error {
	send := func(address, kind, body string) (answer struct{ ID string }, err error) {
		request, err := http.NewRequest("POST", "http://"+address, strings.NewReader(body))
		if err != nil {
			return answer, err
		}
		request.Header.Set("Content-Type", kind)
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return answer, err
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode >= 300 {
			return answer, fmt.Errorf("%s = %d %s %w", address, response.StatusCode, data, err)
		}
		return answer, json.Unmarshal(data, &answer)
	}
	const jsonText = "application/json"
	for group := range groups {
		key := fmt.Sprint("group_", group)
		if _, err := send(groupsAddress+"/admin/groups", jsonText, fmt.Sprintf(`{"key":%q,"name":%q}`, key, key)); err != nil {
			return err
		}
		var members bytes.Buffer
		for i := range groupSize {
			fmt.Fprintln(&members, userID(2*i+group%2))
		}
		upload, err := send(groupsAddress+"/admin/groups/"+key+"/imports?mode=add", "text/plain", members.String())
		if err != nil {
			return err
		}
		if _, err := send(groupsAddress+"/admin/groups/"+key+"/imports/"+upload.ID+"/confirm", jsonText, ""); err != nil {
			return err
		}
	}
	if _, err := send(togglesAddress+"/admin/categories", jsonText, `{"key":"load","name":"Load"}`); err != nil {
		return err
	}
	for i := range toggles {
		when := `{"platforms":["ios"],"min_app_version":"1.2.0","starts_at":"2026-01-01T00:00:00Z"}`
		if i%groupEvery == 0 {
			when = fmt.Sprintf(`{"groups":["group_%d"]}`, i/groupEvery%groups)
		}
		body := fmt.Sprintf(`{"name":"toggle_%d","category":"load","type":"bool","default":false,"owner":"load","rules":[{"when":%s,"value":true}]}`, i, when)
		if _, err := send(togglesAddress+"/admin/feature-toggles", jsonText, body); err != nil {
			return err
		}
	}
	return nil
}

// measure sends requests at a constant rate, one of each user and then of random
// ones. The time of a request counts from the moment when it was due, so a queue
// is not hidden.
func measure(name string, o options, tokens []string) error {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 1000}}
	took := make([]time.Duration, o.rate*o.seconds)
	problems := make([]string, len(took))
	var wait sync.WaitGroup
	begin := time.Now()
	for i := range took {
		due := begin.Add(time.Duration(i) * time.Second / time.Duration(o.rate))
		time.Sleep(time.Until(due))
		wait.Go(func() {
			user := i
			if i >= users {
				user = rand.IntN(users)
			}
			problems[i] = ask(client, tokens[user], isTester(user))
			took[i] = time.Since(due)
		})
	}
	wait.Wait()

	slices.Sort(took)
	part := func(share float64) time.Duration {
		return took[int(float64(len(took)-1)*share)].Round(10 * time.Microsecond)
	}
	fmt.Printf("%s: %d requests at %d per second, p50 %v, p95 %v, p99 %v, max %v\n",
		name, len(took), o.rate, part(.5), part(.95), part(.99), part(1))
	wrong := slices.DeleteFunc(problems, func(problem string) bool { return problem == "" })
	if len(wrong) > 0 {
		slices.Sort(wrong)
		fmt.Printf("  %d wrong answers, such as: %s\n", len(wrong), wrong[len(wrong)/2])
	}
	// If the groups of a new user come too late, the user gets the default. That
	// may happen once in a while.
	if len(wrong) > len(took)/1000 {
		return fmt.Errorf("%s: %d answers are wrong", name, len(wrong))
	}
	if part(.95) > limit {
		return fmt.Errorf("%s: 95%% of the requests take up to %v, the limit is %v", name, part(.95), limit)
	}
	return nil
}

// ask requests the toggles of a user and returns what is wrong with the answer.
func ask(client *http.Client, token string, tester bool) string {
	request, err := http.NewRequest("GET", "http://"+togglesAddress+"/feature-toggles", nil)
	if err != nil {
		return err.Error()
	}
	request.Header.Set("X-Platform", "ios")
	request.Header.Set("X-App-Version", "1.5.0")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(request)
	if err != nil {
		return err.Error()
	}
	defer response.Body.Close()
	var answer struct {
		Toggles map[string]struct{ Value bool }
	}
	err = json.NewDecoder(response.Body).Decode(&answer)
	switch {
	case err != nil || response.StatusCode != http.StatusOK || len(answer.Toggles) != toggles:
		return fmt.Sprintf("status %d, %d toggles, error %v", response.StatusCode, len(answer.Toggles), err)
	case tester && !answer.Toggles["toggle_0"].Value:
		return "a member of the group got the default"
	case !tester && answer.Toggles["toggle_0"].Value:
		return "a user outside the group got the value for members"
	}
	return ""
}
