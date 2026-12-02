package httpx

import (
	"encoding/json"
	"strconv"
)

const maxSafeCents int64 = 1<<53 - 1

type Cents string

func CentsFromInt64(value int64) Cents {
	return Cents(strconv.FormatInt(value, 10))
}

func (amount Cents) MarshalJSON() ([]byte, error) {
	if amount == "" {
		return []byte("0"), nil
	}
	value, err := strconv.ParseInt(string(amount), 10, 64)
	if err == nil && value >= -maxSafeCents && value <= maxSafeCents {
		return strconv.AppendInt(nil, value, 10), nil
	}
	return json.Marshal(string(amount))
}

func (amount *Cents) UnmarshalJSON(data []byte) error {
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return err
	}
	*amount = Cents(number)
	return nil
}
